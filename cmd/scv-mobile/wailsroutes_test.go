//go:build !android

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const routesHarness = `package com.wails.app;

import java.nio.file.Files;
import java.nio.file.Paths;

public class RoutesCheck {
    public static void main(String[] args) throws Exception {
        int failures = 0;
        for (String line : Files.readAllLines(Paths.get(args[0]))) {
            String[] fields = line.split("\t", -1);
            String path = fields[0].equals("<null>") ? null : fields[0];
            boolean engine = fields[1].equals("engine");
            boolean want = fields[2].equals("refused");
            if (WailsRoutes.refuses(path, engine) != want) {
                System.out.println("FAIL " + line);
                failures++;
            }
        }
        System.out.println(failures == 0 ? "ok" : "failures " + failures);
    }
}
`

var routeCases = []struct {
	path            string
	refusedOnApp    bool
	refusedOnEngine bool
}{
	{"/", false, false},
	{"/index.html", false, false},
	{"/assets/runtime", false, false},
	{"<null>", false, false},
	{"/wails/runtime", true, true},
	{"//wails/runtime", true, true},
	{"///wails/runtime", true, true},
	{"/%2Fwails/runtime", true, true},
	{"/%252Fwails/runtime", true, true},
	{`/\wails/runtime`, true, true},
	{`/%5Cwails/runtime`, true, true},
	{"/wails//runtime", true, true},
	{"/Wails/runtime", true, true},
	{"/WAILS/RUNTIME", true, true},
	{"/wails%2Fruntime", true, true},
	{"/wails/%2e/runtime", true, true},
	{"/wails/x/../runtime", true, true},
	{"/wails/runtime?object=1", true, true},
	{"/wails/runtime%3Fobject=1", true, true},
	{"//wails/runtime%3Fobject%3D99", true, true},
	{"/wails/runtime#x", true, true},
	{"/wails/runtime.js", false, true},
	{"/wails/custom.js", false, true},
	{"/wails/stream/ws", false, true},
	{"//wails/runtime.js", false, true},
	{"/__capture__/photo.jpg", false, true},
	{"/%2F__capture__/photo.jpg", false, true},
	{"/__capture__/%252e%252e/cache/x", false, true},
	{"/__capture__/%2e%2e/cache/x", false, true},
	{"/__capture__/../cache/x", false, true},
	{"/wails/%2e%2e/cache/x", false, true},
}

const noJDK = "the WailsRoutes check needs a JDK 17 or newer; to skip it on purpose set SCV_SKIP_JDK_TESTS=1"

func javaTools(t *testing.T) (string, string) {
	t.Helper()
	if os.Getenv("SCV_SKIP_JDK_TESTS") == "1" {
		t.Skip("SKIPPING the WailsRoutes check (SCV_SKIP_JDK_TESTS=1)")
	}
	javac, err := exec.LookPath("javac")
	require.NoError(t, err, noJDK)
	java, err := exec.LookPath("java")
	require.NoError(t, err, noJDK)
	out, err := exec.Command(javac, "-version").CombinedOutput()
	require.NoError(t, err, noJDK+": "+string(out))
	return javac, java
}

func TestWailsRoutes_TheRuntimeCallRouteIsRefusedInEveryFormAndTheRestOnlyWhileTheEnginePageShows(t *testing.T) {
	javac, java := javaTools(t)
	dir := t.TempDir()
	harness := filepath.Join(dir, "RoutesCheck.java")
	require.NoError(t, os.WriteFile(harness, []byte(routesHarness), 0o644))
	var table strings.Builder
	state := func(refused bool) string {
		if refused {
			return "refused"
		}
		return "served"
	}
	for _, c := range routeCases {
		table.WriteString(c.path + "\tapp\t" + state(c.refusedOnApp) + "\n")
		table.WriteString(c.path + "\tengine\t" + state(c.refusedOnEngine) + "\n")
	}
	cases := filepath.Join(dir, "cases.txt")
	require.NoError(t, os.WriteFile(cases, []byte(table.String()), 0o644))

	out, err := exec.Command(javac, "-d", dir, "android/WailsRoutes.java", harness).CombinedOutput()
	require.NoError(t, err, string(out))
	out, err = exec.Command(java, "-cp", dir, "com.wails.app.RoutesCheck", cases).CombinedOutput()

	require.NoError(t, err, string(out))
	require.Equal(t, "ok\n", string(out))
}
