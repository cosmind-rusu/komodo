package logger

import (
	"fmt"
	"log"
	"os"
	"time"
)

var (
	komodoInfoLogger  = log.New(os.Stdout, "", 0)
	komodoErrorLogger = log.New(os.Stderr, "", 0)
)

func komodoTimestamp() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func KomodoInfo(komodoFormat string, komodoArgs ...any) {
	komodoInfoLogger.Println(fmt.Sprintf("[%s] INFO  %s", komodoTimestamp(), fmt.Sprintf(komodoFormat, komodoArgs...)))
}

func KomodoError(komodoFormat string, komodoArgs ...any) {
	komodoErrorLogger.Println(fmt.Sprintf("[%s] ERROR %s", komodoTimestamp(), fmt.Sprintf(komodoFormat, komodoArgs...)))
}

func KomodoFatal(komodoFormat string, komodoArgs ...any) {
	komodoErrorLogger.Println(fmt.Sprintf("[%s] FATAL %s", komodoTimestamp(), fmt.Sprintf(komodoFormat, komodoArgs...)))
	os.Exit(1)
}
