package panel

import (
	"golang.org/x/sys/unix"
)

// quiet prepares the terminal for the panel, and returns the function that puts it back as it was:
//
//   - It turns off the echo. Without this a key pressed while the panel is shown (an Enter, most of the time) is
//     painted into the panel and moves it.
//   - It turns off the translation of the line feed to carriage return + line feed in the output: the renderer
//     moves the cursor down with line feeds, and it counts on the column staying the same.
//
// The input stays in line mode: Ctrl+C still sends the signal, and what was typed is still there for the
// program that reads the terminal next.
func quiet(fd int) (restore func()) {
	saved, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return func() {}
	}
	changed := *saved
	changed.Lflag &^= unix.ECHO
	changed.Oflag &^= unix.ONLCR
	if err := unix.IoctlSetTermios(fd, setTermios, &changed); err != nil {
		return func() {}
	}
	return func() { _ = unix.IoctlSetTermios(fd, setTermios, saved) }
}

// foreground tells if the program is in the foreground process group of the terminal
func foreground(fd int) bool {
	pgrp, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	return err == nil && pgrp == unix.Getpgrp()
}
