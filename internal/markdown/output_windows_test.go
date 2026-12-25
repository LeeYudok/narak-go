package markdown

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestPAE_Markdown_WindowsLockedOutput_Spec(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "report.txt")
	destination := filepath.Join(dir, "report.txt.md")
	writeOutputFixture(t, source, "new document")
	writeOutputFixture(t, destination, "old document")

	name, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	convertErr := ConvertFile(source, dir)
	if err := syscall.CloseHandle(handle); err != nil {
		t.Fatal(err)
	}
	if convertErr == nil {
		t.Fatal("replaced a locked file")
	}
	checkOutputFixture(t, destination, "old document")
	checkNoOutputTemps(t, dir)
	if err := ConvertFile(source, dir); err != nil {
		t.Fatal(err)
	}
	checkOutputFixture(t, destination, "new document\n")
}
