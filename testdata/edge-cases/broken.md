# Broken markdown

None of this should crash mcat.

## Bad mermaid

```mermaid
graph LR
  A -->
  --> B
  this is not mermaid at all
```

## Empty mermaid

```mermaid
```

## Malformed table

| a | b |
|---|
| 1 | 2 | 3 |

## Empty and odd links

- [](empty-text.md)
- [no target]()
- [spaces in target](my file.md)
- [only anchor with caps](#Bad-Mermaid)
- [up too far](../../../../../../etc/passwd)
- [a directory](../guide/)

## Heading with trailing hashes ##

####### Seven hashes is not a heading

#Missing space is not a heading either

## Unclosed code fence

```python
def never_closed():
    return "the fence below is missing"
