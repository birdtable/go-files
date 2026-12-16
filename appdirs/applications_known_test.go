package appdirs

import (
	"slices"
	"testing"
)

// Windows' folders are the known folders the system answers, and a variable stands in for one only
// where its call failed or answered no absolute path, held on every system.
//
// What it costs when this fails: a program that looks for an installed program in the folders a
// variable names, where the system moved Program Files, says a program installed there is not.
func TestWindowsTakesEachKnownFolderAndAVariableOnlyWhereItsCallFailed(t *testing.T) {
	t.Parallel()
	env := map[string]string{"LOCALAPPDATA": `V:\Local`, "ProgramFiles": `V:\PF`, "ProgramW6432": `V:\PF64`, "ProgramFiles(x86)": `V:\PF86`}
	all := known{user: `K:\User\Programs`, x64: `K:\PF64`, files: `K:\PF`, x86: `K:\PF86`}
	cases := []struct {
		what string
		kf   known
		env  map[string]string
		want []string
	}{
		{"every call answers: the variables unread", all, env, []string{`K:\User\Programs`, `K:\PF64`, `K:\PF86`}},
		{"no call answers: the variables", known{}, env, []string{`V:\Local\Programs`, `V:\PF64`, `V:\PF86`}},
		{"no call and no variable: the defaults", known{}, nil, []string{`C:\Users\u\AppData\Local\Programs`, `C:\Program Files`}},
		{"ProgramFilesX64 fails: ProgramFiles", known{user: all.user, files: `K:\PF`, x86: all.x86}, env, []string{`K:\User\Programs`, `K:\PF`, `K:\PF86`}},
		{"a 32-bit program on 64-bit Windows, whose ProgramFiles is the 32-bit folder: ProgramW6432", known{user: all.user, files: `K:\PF86`, x86: `K:\PF86`}, env,
			[]string{`K:\User\Programs`, `V:\PF64`, `K:\PF86`}},
		{"32-bit Windows, where ProgramFilesX86 is ProgramFiles and no ProgramW6432 is set: once", known{user: all.user, files: `K:\PF`, x86: `K:\PF`}, map[string]string{"ProgramFiles": `K:\PF`},
			[]string{`K:\User\Programs`, `K:\PF`}},
		{"a call that answers a share or a relative path: the variable", known{user: `Programs`, x64: `\\host\share`, x86: `\\host\share\x86`}, env,
			[]string{`V:\Local\Programs`, `V:\PF64`, `V:\PF86`}},
		{"a drive root, from a call or a variable, kept a root, not the drive's current folder", known{user: `D:\`, x64: `E:\\`}, map[string]string{"ProgramFiles(x86)": `F:/`},
			[]string{`D:\`, `E:\`, `F:\`}},
	}
	for _, c := range cases {
		got := windowsApplications(`C:\Users\u`, func(k string) string { return c.env[k] }, c.kf)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
}
