// Command rtime runs a command and prints its wall time, CPU time and
// peak RSS, as /usr/bin/time -v would, in one line on stderr:
//
//	rtime [-o file] [-q] command args...
//
// With -q the command's stdout is discarded. With -o the line is
// appended to file instead.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func main() {
	out := flag.String("o", "", "append the result line to this file")
	quiet := flag.Bool("q", false, "discard the command's stdout")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "usage: rtime [-o file] [-q] command args...")
		os.Exit(2)
	}
	cmd := exec.Command(flag.Arg(0), flag.Args()[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if *quiet {
		cmd.Stdout = io.Discard
	}
	start := time.Now()
	err := cmd.Run()
	wall := time.Since(start)
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			fmt.Fprintln(os.Stderr, "rtime:", err)
			os.Exit(127)
		}
	}
	ru := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	user := time.Duration(ru.Utime.Nano())
	sys := time.Duration(ru.Stime.Nano())
	line := fmt.Sprintf("wall_ms=%.1f user_ms=%.1f sys_ms=%.1f cpu_ms=%.1f maxrss_mb=%.1f exit=%d\n",
		ms(wall), ms(user), ms(sys), ms(user+sys), float64(ru.Maxrss)/1024, code)
	if *out != "" {
		f, err := os.OpenFile(*out, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			f.WriteString(line)
			f.Close()
		}
	} else {
		os.Stderr.WriteString(line)
	}
	os.Exit(code)
}

func ms(d time.Duration) float64 { return float64(d) / 1e6 }
