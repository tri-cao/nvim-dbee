package plugin

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/neovim/go-client/nvim"
)

type Logger struct {
	vim          *nvim.Nvim
	logger       *log.Logger
	file         *os.File
	triedFileSet bool
}

func NewLogger(vim *nvim.Nvim) *Logger {
	return &Logger{
		vim:          vim,
		logger:       log.New(os.Stdout, "", log.Ldate|log.Ltime),
		triedFileSet: false,
	}
}

// cacheDir mirrors stdpath("cache") without an RPC call. Logging can happen
// before the RPC server starts serving, where a call to Neovim would deadlock.
func cacheDir() (string, error) {
	appName := os.Getenv("NVIM_APPNAME")
	if appName == "" {
		appName = "nvim"
	}
	if dir := os.Getenv("XDG_CACHE_HOME"); dir != "" {
		return filepath.Join(dir, appName), nil
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "Temp", appName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".cache", appName), nil
}

func (l *Logger) setupFile() error {
	fileName, err := cacheDir()
	if err != nil {
		return err
	}
	fileName = filepath.Join(fileName, "dbee", "dbee.log")
	if err := os.MkdirAll(filepath.Dir(fileName), 0o755); err != nil {
		return err
	}

	file, err := os.OpenFile(fileName, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o666)
	if err != nil {
		return err
	}

	l.file = file
	l.logger.SetOutput(file)
	return nil
}

func (l *Logger) Close() {
	if l.file != nil {
		l.file.Close()
	}
}

func (l *Logger) log(level, message string) {
	if l.file == nil && !l.triedFileSet {
		err := l.setupFile()
		if err != nil {
			l.logger.Print(err)
		}
		l.triedFileSet = true
	}

	l.logger.Printf("[%s]: %s", level, message)
}

func (l *Logger) Infof(format string, args ...any) {
	l.log("info", fmt.Sprintf(format, args...))
}

func (l *Logger) Errorf(format string, args ...any) {
	l.log("error", fmt.Sprintf(format, args...))
}
