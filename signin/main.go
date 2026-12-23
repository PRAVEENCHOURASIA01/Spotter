// Windows runs this at sign-in when Spotter comes from the Microsoft Store, because a Store app can't be given "--background" there.
package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
)

func main() {
	program, err := os.Executable()
	if err == nil {
		err = exec.Command(filepath.Join(filepath.Dir(program), "Spotter.exe"), "--background").Start()
	}
	if err != nil {
		log.Fatal(err)
	}
}
