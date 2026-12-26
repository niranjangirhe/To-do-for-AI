package main

// The Windows app's service (docs/WINDOWS-APP-PLAN.md W2): a per-user
// scheduled task that runs `todow.exe serve --quiet --service` at log on.
// A normal user can register it without admin. Task Scheduler doesn't
// restart a task whose program exits with an error, so `serve --service`
// supervises its own server process (supervise_windows.go).

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"github.com/niranjangirhe/To-do-for-AI/internal/config"
	"github.com/niranjangirhe/To-do-for-AI/internal/localserver"
)

const createNoWindow = 0x08000000

type taskService struct{ name string }

func appService() localserver.Service {
	if sideBySide() {
		return nil
	}
	return taskService{name: taskName()}
}

// sideBySide reports a copy run with its own data folder (FETCHUP_HOME).
// The scheduled task is one per user and always serves the default data
// folder, so such a copy must never start, end, register or remove it:
// that would act on the user's real server.
func sideBySide() bool { return config.HomeOverride() != "" }

// taskName includes the user name: task names are shared by every account
// on the machine.
func taskName() string { return "Fetchup Server (" + taskUser() + ")" }

// oldTaskName is the task's name before 0.6. enableService and
// disableService remove it.
func oldTaskName() string { return "To-do for AI Server (" + taskUser() + ")" }

func taskUser() string {
	u := os.Getenv("USERNAME")
	if u == "" {
		u = "user"
	}
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`\/:*?"<>|`, r) {
			return '_'
		}
		return r
	}, u)
}

// schtasks runs schtasks.exe without a console window: todo may itself be
// running without one (started by the app), and a console child would open
// a new window.
func schtasks(args ...string) ([]byte, error) {
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "schtasks.exe"), args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err != nil {
		return out.Bytes(), fmt.Errorf("schtasks %s: %v: %s", args[0], err, strings.TrimSpace(out.String()))
	}
	return out.Bytes(), nil
}

// Registered reports whether the task exists and is enabled.
func (s taskService) Registered() bool {
	t, err := s.query()
	return err == nil && t.enabled
}

// Program is the program the task runs, or "" if there is no task. The
// app compares it with its own todow.exe to find a task left by another
// copy of the app.
func (s taskService) Program() string {
	t, err := s.query()
	if err != nil {
		return ""
	}
	return t.command
}

func (s taskService) query() (taskInfo, error) {
	out, err := schtasks("/Query", "/TN", s.name, "/XML")
	if err != nil {
		return taskInfo{}, err
	}
	return parseTask(out)
}

type taskInfo struct {
	enabled bool
	command string
}

// parseTask reads Settings/Enabled and the first Exec command from a
// task's XML. Status text from schtasks is translated, so the XML is the
// reliable source.
func parseTask(x []byte) (taskInfo, error) {
	// schtasks prints the text in the console's code page but keeps the
	// UTF-16 declaration, which encoding/xml refuses.
	x = bytes.Replace(x, []byte(`encoding="UTF-16"`), nil, 1)
	var t struct {
		Settings struct {
			Enabled *bool `xml:"Enabled"`
		} `xml:"Settings"`
		Exec []struct {
			Command string `xml:"Command"`
		} `xml:"Actions>Exec"`
	}
	if err := xml.Unmarshal(x, &t); err != nil {
		return taskInfo{}, err
	}
	info := taskInfo{enabled: t.Settings.Enabled == nil || *t.Settings.Enabled}
	if len(t.Exec) > 0 {
		info.command = strings.Trim(strings.TrimSpace(t.Exec[0].Command), `"`)
	}
	return info, nil
}

// Kick starts the task now. If it is already running nothing changes
// (MultipleInstancesPolicy IgnoreNew).
func (s taskService) Kick() error {
	_, err := schtasks("/Run", "/TN", s.name)
	return err
}

// Restart ends the task, which also ends its server (job object), and
// starts it again.
func (s taskService) Restart() error {
	schtasks("/End", "/TN", s.name) // fails when not running; that's fine
	return s.Kick()
}

// enableService registers the task to run exe at log on, and starts it.
func enableService(exe string) error {
	if sideBySide() {
		return errors.New("FETCHUP_HOME is set; the scheduled task always serves the default data folder, so it isn't changed for another one")
	}
	user := os.Getenv("USERNAME")
	if d := os.Getenv("USERDOMAIN"); d != "" {
		user = d + `\` + user
	}
	f, err := os.CreateTemp("", "todo-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(utf16LE(taskXML(user, exe)))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if _, err := removeTask(oldTaskName()); err != nil {
		return err
	}
	name := taskName()
	if _, err := schtasks("/Create", "/TN", name, "/XML", f.Name(), "/F"); err != nil {
		return err
	}
	return taskService{name: name}.Kick()
}

// disableService ends and deletes the task. Not registered is not an error.
func disableService() (bool, error) {
	if sideBySide() {
		return false, nil
	}
	old, oldErr := removeTask(oldTaskName())
	removed, err := removeTask(taskName())
	return old || removed, errors.Join(oldErr, err)
}

func removeTask(name string) (bool, error) {
	if _, err := schtasks("/Query", "/TN", name); err != nil {
		return false, nil
	}
	schtasks("/End", "/TN", name)
	if _, err := schtasks("/Delete", "/TN", name, "/F"); err != nil {
		return false, err
	}
	return true, nil
}

func taskXML(user, exe string) string {
	esc := func(s string) string {
		var b strings.Builder
		xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.4" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Runs the Fetchup server for your AI agents. Added by Fetchup; remove it from the app's Settings.</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>` + esc(user) + `</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>` + esc(user) + `</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings>
      <StopOnIdleEnd>false</StopOnIdleEnd>
      <RestartOnIdle>false</RestartOnIdle>
    </IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>5</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>3</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + esc(exe) + `</Command>
      <Arguments>serve --quiet --service</Arguments>
    </Exec>
  </Actions>
</Task>
`
}

// utf16LE encodes s with a byte order mark, the form schtasks /XML reads.
func utf16LE(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2, 2+2*len(u))
	b[0], b[1] = 0xFF, 0xFE
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	return b
}

// serviceExe is the program the task runs: todow.exe (no console window)
// next to the stable todo.exe, else next to this binary.
func serviceExe() (string, error) {
	var dirs []string
	if p, err := stableTodoPath(); err == nil {
		dirs = append(dirs, filepath.Dir(p))
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, d := range dirs {
		p := filepath.Join(d, "todow.exe")
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.New("todow.exe (the build without a console window) isn't next to todo.exe; pass --exe")
}
