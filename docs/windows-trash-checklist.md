# Windows manual test: delete and Undo Delete

The Recycle Bin code (`internal/ide/trash_windows.go`) is vetted with
`GOOS=windows` and unit-tested for its pure parts, but never ran on Windows in
CI. Try these by hand on a real Windows machine before a release. Use a
throwaway project.

1. Delete and undo: delete a file in the explorer, press `Undo` in the toast,
   then delete two files of the same name one after the other and use
   `Edit > Undo Delete` twice. Each comes back to its own place, and never
   over a file that exists.
2. Folder: delete a folder with files, then undo it.
3. Unsaved edits: type in a file without saving, delete it. The question names
   the unsaved edits. After `Undo` the tab returns with your text, still
   marked as changed.
4. Windows shell warning: delete a file larger than the Recycle Bin limit.
   The system asks to delete it permanently. Answer No: nothing happens and
   PageZero asks nothing more. Answer Yes: the file is gone and there is no
   Undo.
5. Locked file: open the file in another program that locks it, then delete.
   The status says the item is in use; nothing is deleted.
6. Bin off: use a drive whose Recycle Bin is turned off (a USB stick). Delete
   asks "delete permanently?" and gives no Undo.
7. Junction: put the project behind a junction (`mklink /J`). Delete and Undo
   work.
8. `subst` drive (untested, by reading only): `subst S: C:\work`, open the
   project as `S:\proj`, delete a file and press `Undo`. The bin entry is
   found by file and folder name among the fixed drives only (network drives and card readers are never read, so the click cannot hang); with two equal candidates there is no Undo
   button, which is the safe outcome.
9. UNC path (`\\server\share\proj`): delete works; there is no Undo button
   (a network share has no Recycle Bin of its own).
10. Opt-in test: `PAGEZERO_TEST_RECYCLE=1 go test ./internal/ide -run RecycleBinUndoWindows`.
