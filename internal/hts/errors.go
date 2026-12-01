package hts

import "fmt"

type HtsError struct {
	Msg      string
	Hint     string
	ExitCode int
}

func (e *HtsError) Error() string { return e.Msg }

func htsErr(msg string, hint string, code int) *HtsError {
	if code == 0 {
		code = 1
	}
	return &HtsError{Msg: msg, Hint: hint, ExitCode: code}
}

func usageError(msg, hint string) *HtsError {
	return htsErr(msg, hint, 2)
}

func errHint(err error) (msg string, hint string, code int) {
	if e, ok := err.(*HtsError); ok {
		return e.Msg, e.Hint, e.ExitCode
	}
	if err == nil {
		return "", "", 1
	}
	return err.Error(), "", 1
}

func fmtErr(format string, args ...any) string { return fmt.Sprintf(format, args...) }
