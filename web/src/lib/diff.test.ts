import { expect, test } from 'vitest'
import { diffs } from './diff'

test('a diff is cut into files', () => {
  const d = diffs('diff --git a/x y.txt b/x y.txt\nindex 1..2 100644\n--- a/x y.txt\n+++ b/x y.txt\n@@ -1 +1,2 @@\n-one\n+two\n+--- three\ndiff --git a/n.txt b/n.txt\nnew file mode 100644\n--- /dev/null\n+++ b/n.txt\n@@ -0,0 +1 @@\n+a\ndiff --git a/o b/p\nrename from o\nrename to p\ndiff --git a/i.png b/i.png\nBinary files a/i.png and b/i.png differ\n')
  expect(d.map((f) => [f.name, f.kind, f.plus, f.minus])).toEqual([['x y.txt', 'changed', 2, 1], ['n.txt', 'new', 1, 0], ['p', 'renamed', 0, 0], ['i.png', 'changed', 0, 0]])
  expect(d[1]!.lines).toEqual(['@@ -0,0 +1 @@', '+a'])
  expect(diffs('')).toEqual([])
})
