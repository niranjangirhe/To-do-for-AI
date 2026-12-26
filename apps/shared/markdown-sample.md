# Every Markdown element

Text with **bold**, *italic*, `code`, a [link](https://example.com/page) and a bare address: https://example.com/docs.
A line break in a paragraph stays. Raw HTML shows as written: <b>not bold</b>. This one must not be a link: [no](javascript:alert(1)).

## Lists

- First, with a second line
  that belongs to it
- Nested:
  - one level down
    - two levels down

  ```sh
  todo status   # code that belongs to the item
  ```

  Text after the code.
- [x] Done
- [ ] Not done

## Quote

> A quote with **bold** text.
>
> - a list
> - in it
>
> ```
> and code
> ```
>
> | Table | in a quote |
> |---|---|
> | one | two |
>
> > and a quote in the quote

## Code

````md
```sh
echo "a fence of three inside one of four, and a line that is much longer than the pane is wide, so that it has to scroll or wrap somewhere"
```
````

## Table, two columns

| Setting | What it does |
|---|---|
| `sync` | Keeps a copy of the list on this computer and sends changes in the background, also after hours without internet. |
| `name` | Your name. |

## Table with wrapping, bold, code and links

| Element | Mac | Windows |
|---|---|---|
| Quote with a list, code or **several paragraphs** | Handled | Each line is its own quote, nothing inside it is recognised, so a list in it shows its dashes |
| Rule written `- - -` | Handled | See [the plan](https://example.com/plan) for what happens to this one |
| A pipe \| in a cell, and `<br>` | first line<br>second line | Handled |

## Table, eight columns

| Item | Mon | Tue | Wed | Thu | Fri | Total | Comment |
|:---|---:|---:|---:|---:|---:|---:|:---:|
| Tables that wrap | 1 | 22 | 333 | 4444 | 55555 | 60355 | centred, and long enough to need a second line |
| Lists | 10 | 20 | 30 | 40 | 50 | 150 | short |

## Table, eight columns of text

| Goal | Owner | Decision | Reason | Rejected | Files | Checked | Open |
|---|---|---|---|---|---|---|---|
| Make tables readable | Somebody | Measure the columns first | Wrapped rows overlapped | Removing the scroll view | apps/mac/Sources/TodoForAI/MarkdownView.swift | On the Mac, light and dark | Windows on a real computer |

## Table without outer pipes

Name | Count
--- | ---:
apples | 12
pears | 3

- - -

Before a line.

***

After a line.
