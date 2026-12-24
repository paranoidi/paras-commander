package ops

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/paranoidi/paras-commander/internal/archive"
	"github.com/paranoidi/paras-commander/internal/cmdrun"
	"github.com/paranoidi/paras-commander/internal/localfs"
)

func TestFilterArchiveEntries(t *testing.T) {
	entries := []localfs.Entry{
		{Name: "a.zip", Path: "/a.zip", Type: localfs.EntryFile},
		{Name: "b.txt", Path: "/b.txt", Type: localfs.EntryFile},
		{Name: "c", Path: "/c", Type: localfs.EntryDirectory},
	}
	paths, skipped := FilterArchiveEntries(entries)
	if len(paths) != 1 || paths[0] != "/a.zip" || skipped != 2 {
		t.Fatalf("paths=%v skipped=%d", paths, skipped)
	}
}

func TestPlanExtractRequiresDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.zip")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	tc := archive.Toolchain{Unzip: "/bin/unzip"}
	_, _, err := PlanExtract([]string{file}, filepath.Join(dir, "missing"), tc)
	if err == nil {
		t.Fatal("expected error for missing destination")
	}
}

func TestExecuteExtractTarGz(t *testing.T) {
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("tar not in PATH")
	}
	srcDir := t.TempDir()
	destDir := t.TempDir()
	inner := filepath.Join(srcDir, "hello.txt")
	if err := os.WriteFile(inner, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(srcDir, "pack.tar.gz")
	cmd := exec.Command("tar", "-czf", archivePath, "-C", srcDir, "hello.txt")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	tc := archive.ProbeToolchain()
	plan, _, err := PlanExtract([]string{archivePath}, destDir, tc)
	if err != nil {
		t.Fatal(err)
	}
	done, err := ExecuteExtract(context.Background(), plan, nil)
	if err != nil {
		t.Fatalf("ExecuteExtract: %v", err)
	}
	if done != 1 {
		t.Fatalf("done = %d, want 1", done)
	}
	got := filepath.Join(destDir, "hello.txt")
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("extracted file: %v", err)
	}
}

func TestPlanExtractSkipsExistingStreamOutput(t *testing.T) {
	srcDir := t.TempDir()
	destDir := t.TempDir()
	archivePath := filepath.Join(srcDir, "meadow.gz")
	writeGzipFile(t, archivePath, "incoming-thicket")
	existing := filepath.Join(destDir, "meadow")
	if err := os.WriteFile(existing, []byte("keep-harbor"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan, skipped, err := PlanExtract([]string{archivePath}, destDir, archive.Toolchain{Gzip: "/bin/gzip"})
	if err == nil {
		t.Fatal("expected plan error when the only stream target already exists")
	}
	if len(plan.Items) != 0 {
		t.Fatalf("items = %d, want none planned over an existing stream target", len(plan.Items))
	}
	if !skipMentions(skipped, "already exists") {
		t.Fatalf("skipped = %v, want already-exists reason", skipped)
	}
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "keep-harbor" {
		t.Fatalf("existing output replaced: %q", got)
	}
}

func TestPlanExtractSkipsDuplicateStreamBasenames(t *testing.T) {
	srcA := t.TempDir()
	srcB := t.TempDir()
	destDir := t.TempDir()
	first := filepath.Join(srcA, "meadow.gz")
	second := filepath.Join(srcB, "meadow.gz")
	writeGzipFile(t, first, "first-harbor")
	writeGzipFile(t, second, "second-thicket")

	plan, skipped, err := PlanExtract([]string{first, second}, destDir, archive.Toolchain{Gzip: "/bin/gzip"})
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Items) != 1 || plan.Items[0].Path != first {
		t.Fatalf("items = %+v, want only first archive", plan.Items)
	}
	if !skipMentions(skipped, "collides") {
		t.Fatalf("skipped = %v, want colliding-basename reason", skipped)
	}
}

func TestExecuteExtractExistingStreamOutputPreserved(t *testing.T) {
	tc := requireGzipToolchain(t)
	srcDir := t.TempDir()
	destDir := t.TempDir()
	archivePath := filepath.Join(srcDir, "meadow.gz")
	writeGzipFile(t, archivePath, "incoming-thicket")
	existing := filepath.Join(destDir, "meadow")
	if err := os.WriteFile(existing, []byte("keep-harbor"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := ExtractPlan{
		Items:       []ExtractItem{{Path: archivePath, Format: archive.FormatGz}},
		Destination: destDir,
		Toolchain:   tc,
	}
	done, err := ExecuteExtract(context.Background(), plan, nil)
	if err == nil {
		t.Fatal("expected error when stream destination already exists")
	}
	if done != 0 {
		t.Fatalf("done = %d, want 0", done)
	}
	got, readErr := os.ReadFile(existing)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "keep-harbor" {
		t.Fatalf("existing output replaced: %q", got)
	}
}

func TestExecuteExtractDuplicateStreamBasenames(t *testing.T) {
	tc := requireGzipToolchain(t)
	srcA := t.TempDir()
	srcB := t.TempDir()
	destDir := t.TempDir()
	first := filepath.Join(srcA, "meadow.gz")
	second := filepath.Join(srcB, "meadow.gz")
	writeGzipFile(t, first, "first-harbor")
	writeGzipFile(t, second, "second-thicket")

	plan := ExtractPlan{
		Items: []ExtractItem{
			{Path: first, Format: archive.FormatGz},
			{Path: second, Format: archive.FormatGz},
		},
		Destination: destDir,
		Toolchain:   tc,
	}
	done, err := ExecuteExtract(context.Background(), plan, nil)
	if err == nil {
		t.Fatal("expected error for colliding stream basename")
	}
	if done != 1 {
		t.Fatalf("done = %d, want 1 (first archive only)", done)
	}
	got, readErr := os.ReadFile(filepath.Join(destDir, "meadow"))
	if readErr != nil {
		t.Fatal(readErr)
	}
	if string(got) != "first-harbor" {
		t.Fatalf("output = %q, want first-harbor (second must not replace)", got)
	}
}

func TestExecuteExtractStreamSkipAndCancel(t *testing.T) {
	tc := requireGzipToolchain(t)

	t.Run("skip", func(t *testing.T) {
		srcDir := t.TempDir()
		destDir := t.TempDir()
		blocked := filepath.Join(srcDir, "meadow.gz")
		other := filepath.Join(srcDir, "tulip.gz")
		writeGzipFile(t, blocked, "incoming-thicket")
		writeGzipFile(t, other, "fresh-tulip")
		existing := filepath.Join(destDir, "meadow")
		if err := os.WriteFile(existing, []byte("keep-harbor"), 0o644); err != nil {
			t.Fatal(err)
		}

		plan := ExtractPlan{
			Items: []ExtractItem{
				{Path: blocked, Format: archive.FormatGz},
				{Path: other, Format: archive.FormatGz},
			},
			Destination: destDir,
			Toolchain:   tc,
			Conflict: func(_ context.Context, src, dest string, facts FileConflictFacts) (ConflictResolution, error) {
				_ = src
				_ = facts
				if dest == existing {
					return ow(false), nil
				}
				return ow(false), fmt.Errorf("unexpected conflict for %q", dest)
			},
		}
		done, err := ExecuteExtract(context.Background(), plan, nil)
		if err != nil {
			t.Fatalf("skip should not fail the job: %v", err)
		}
		if done != 1 {
			t.Fatalf("done = %d, want 1 (second archive)", done)
		}
		got, readErr := os.ReadFile(existing)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(got) != "keep-harbor" {
			t.Fatalf("skipped dest replaced: %q", got)
		}
		otherOut, readErr := os.ReadFile(filepath.Join(destDir, "tulip"))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(otherOut) != "fresh-tulip" {
			t.Fatalf("other archive output = %q, want fresh-tulip", otherOut)
		}
	})

	t.Run("cancel", func(t *testing.T) {
		srcDir := t.TempDir()
		destDir := t.TempDir()
		blocked := filepath.Join(srcDir, "meadow.gz")
		other := filepath.Join(srcDir, "tulip.gz")
		writeGzipFile(t, blocked, "incoming-thicket")
		writeGzipFile(t, other, "fresh-tulip")
		existing := filepath.Join(destDir, "meadow")
		if err := os.WriteFile(existing, []byte("keep-harbor"), 0o644); err != nil {
			t.Fatal(err)
		}
		cancelErr := errors.New("canceled by user")

		plan := ExtractPlan{
			Items: []ExtractItem{
				{Path: blocked, Format: archive.FormatGz},
				{Path: other, Format: archive.FormatGz},
			},
			Destination: destDir,
			Toolchain:   tc,
			Conflict: func(_ context.Context, src, dest string, facts FileConflictFacts) (ConflictResolution, error) {
				_ = src
				_ = dest
				_ = facts
				return ow(false), cancelErr
			},
		}
		done, err := ExecuteExtract(context.Background(), plan, nil)
		if !errors.Is(err, cancelErr) {
			t.Fatalf("err = %v, want canceled by user", err)
		}
		if done != 0 {
			t.Fatalf("done = %d, want 0", done)
		}
		got, readErr := os.ReadFile(existing)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if string(got) != "keep-harbor" {
			t.Fatalf("canceled dest replaced: %q", got)
		}
		if _, statErr := os.Stat(filepath.Join(destDir, "tulip")); !os.IsNotExist(statErr) {
			t.Fatal("cancel must not extract remaining archives")
		}
	})
}

func TestExecuteExtractTarExistingMemberPreserved(t *testing.T) {
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("tar not in PATH")
	}
	srcDir := t.TempDir()
	destDir := t.TempDir()
	inner := filepath.Join(srcDir, "meadow.txt")
	if err := os.WriteFile(inner, []byte("incoming-thicket"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(srcDir, "harbor.tar.gz")
	cmd := exec.Command("tar", "-czf", archivePath, "-C", srcDir, "meadow.txt")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(destDir, "meadow.txt")
	if err := os.WriteFile(existing, []byte("keep-harbor"), 0o644); err != nil {
		t.Fatal(err)
	}

	plan := ExtractPlan{
		Items:       []ExtractItem{{Path: archivePath, Format: archive.FormatTarGz}},
		Destination: destDir,
		Toolchain:   archive.ProbeToolchain(),
	}
	_, _ = ExecuteExtract(context.Background(), plan, nil)
	got, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "keep-harbor" {
		t.Fatalf("tar replaced existing member: %q", got)
	}
}

func writeGzipFile(t *testing.T, path, content string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := gzip.NewWriter(f)
	if _, err := w.Write([]byte(content)); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func requireGzipToolchain(t *testing.T) archive.Toolchain {
	t.Helper()
	tc := archive.ProbeToolchain()
	if tc.Gzip == "" {
		t.Skip("gzip not in PATH")
	}
	return tc
}

func skipMentions(skipped []string, needle string) bool {
	for _, s := range skipped {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}

func TestExecuteExtractAsDirectory(t *testing.T) {
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("tar not in PATH")
	}
	srcDir := t.TempDir()
	destDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "lantern.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(srcDir, "orchard.tar.gz")
	if err := exec.Command("tar", "-czf", archivePath, "-C", srcDir, "lantern.txt").Run(); err != nil {
		t.Fatal(err)
	}
	plan, _, err := PlanExtract([]string{archivePath}, destDir, archive.ProbeToolchain())
	if err != nil {
		t.Fatal(err)
	}
	plan.AsDirectory = true
	if _, err := ExecuteExtract(context.Background(), plan, nil); err != nil {
		t.Fatalf("ExecuteExtract: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destDir, "orchard", "lantern.txt")); err != nil {
		t.Fatalf("extracted into stripped-name subdirectory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(destDir, "lantern.txt")); err == nil {
		t.Fatal("member also extracted at destination top level")
	}
}

// TestExecuteExtractPassword extracts two archives sharing one password: the first answer is
// wrong (so the prompt repeats with retry=true), the accepted one is reused for the second archive.
func TestExecuteExtractPassword(t *testing.T) {
	tc := archive.ProbeToolchain()
	for _, tt := range []struct {
		name string
		f    archive.Format
		pack func(archivePath, member string) *exec.Cmd
	}{
		{"zip", archive.FormatZip, func(a, m string) *exec.Cmd { return exec.Command("zip", "-q", "-P", "willow", a, m) }},
		{"7z", archive.FormatSevenZ, func(a, m string) *exec.Cmd { return exec.Command(tc.SevenZ, "a", "-pwillow", "-mhe=on", a, m) }},
		{"rar", archive.FormatRar, func(a, m string) *exec.Cmd { return exec.Command("rar", "a", "-pwillow", a, m) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if !tt.f.Available(tc) {
				t.Skipf("%s not available", tt.f.RequiredToolName())
			}
			srcDir, destDir := t.TempDir(), t.TempDir()
			var paths []string
			for _, base := range []string{"lantern", "orchard"} {
				member := base + ".txt"
				if err := os.WriteFile(filepath.Join(srcDir, member), []byte("hi"), 0o644); err != nil {
					t.Fatal(err)
				}
				cmd := tt.pack(filepath.Join(srcDir, base+tt.f.Suffix()), member)
				cmd.Dir = srcDir
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Skipf("cannot create encrypted archive: %v: %s", err, out)
				}
				paths = append(paths, filepath.Join(srcDir, base+tt.f.Suffix()))
			}
			plan, _, err := PlanExtract(paths, destDir, tc)
			if err != nil {
				t.Fatal(err)
			}
			var retries []bool
			plan.Password = func(_ context.Context, _ string, retry bool) (string, bool) {
				retries = append(retries, retry)
				if !retry {
					return "meadow", true // wrong
				}
				return "willow", true
			}
			done, err := ExecuteExtract(context.Background(), plan, nil)
			if err != nil || done != 2 {
				t.Fatalf("done=%d err=%v", done, err)
			}
			// The wrong guess is rejected, the right one is remembered for the second archive.
			if len(retries) != 2 || retries[0] || !retries[1] {
				t.Fatalf("password asked with retry=%v, want [false true]", retries)
			}
			for _, m := range []string{"lantern.txt", "orchard.txt"} {
				if _, err := os.Stat(filepath.Join(destDir, m)); err != nil {
					t.Fatalf("not extracted: %v", err)
				}
			}
		})
	}
}

func TestExecuteExtractPasswordCanceledSkipsArchive(t *testing.T) {
	tc := archive.ProbeToolchain()
	if _, err := exec.LookPath("zip"); err != nil || !archive.FormatZip.Available(tc) {
		t.Skip("zip/unzip not available")
	}
	srcDir, destDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(srcDir, "heron.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("zip", "-q", "-P", "willow", "meadow.zip", "heron.txt")
	cmd.Dir = srcDir
	if err := cmd.Run(); err != nil {
		t.Skipf("cannot create encrypted zip: %v", err)
	}
	plan, _, err := PlanExtract([]string{filepath.Join(srcDir, "meadow.zip")}, destDir, tc)
	if err != nil {
		t.Fatal(err)
	}
	plan.Password = func(context.Context, string, bool) (string, bool) { return "", false }
	var reason string
	plan.OnItem = func(_ PlanItem, res ItemResult, r string) {
		if res == ItemSkipped {
			reason = r
		}
	}
	done, err := ExecuteExtract(context.Background(), plan, nil)
	if err != nil || done != 0 || reason != ReasonNoPassword {
		t.Fatalf("done=%d err=%v reason=%q", done, err, reason)
	}
}

func TestExecuteExtractOutputCapturesToolRun(t *testing.T) {
	if _, err := exec.LookPath("tar"); err != nil {
		t.Skip("tar not in PATH")
	}
	srcDir, destDir := t.TempDir(), t.TempDir()
	member := "lantern.txt"
	if err := os.WriteFile(filepath.Join(srcDir, member), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(srcDir, "orchard.tar")
	if err := exec.Command("tar", "-cf", archivePath, "-C", srcDir, member).Run(); err != nil {
		t.Fatal(err)
	}
	tc := archive.ProbeToolchain()
	plan, _, err := PlanExtract([]string{archivePath}, destDir, tc)
	if err != nil {
		t.Fatal(err)
	}
	var out cmdrun.CappedWriter
	out.SetMaxIfZero(cmdrun.MaxStreamBytes)
	plan.Output = &out
	if done, err := ExecuteExtract(context.Background(), plan, nil); err != nil || done != 1 {
		t.Fatalf("done=%d err=%v", done, err)
	}
	got := string(out.Bytes())
	if !strings.HasPrefix(got, "$ ") || !strings.Contains(got, "tar ") || !strings.Contains(got, archivePath) {
		t.Fatalf("output lacks the command header: %q", got)
	}
	if !strings.Contains(got, "\n"+member+"\n") {
		t.Fatalf("output lacks the -v member line %q: %q", member, got)
	}
}

func TestExecuteExtractOutputStreamFormatTeesStderrOnly(t *testing.T) {
	tc := requireGzipToolchain(t)
	srcDir, destDir := t.TempDir(), t.TempDir()
	archivePath := filepath.Join(srcDir, "meadow.gz")
	writeGzipFile(t, archivePath, "decompressed-harbor")
	plan := ExtractPlan{Items: []ExtractItem{{Path: archivePath, Format: archive.FormatGz}}, Destination: destDir, Toolchain: tc}
	var out cmdrun.CappedWriter
	out.SetMaxIfZero(cmdrun.MaxStreamBytes)
	plan.Output = &out
	if _, err := ExecuteExtract(context.Background(), plan, nil); err != nil {
		t.Fatal(err)
	}
	got := string(out.Bytes())
	if !strings.HasPrefix(got, "$ ") || !strings.Contains(got, archivePath) {
		t.Fatalf("output lacks the command header: %q", got)
	}
	if strings.Contains(got, "decompressed-harbor") {
		t.Fatalf("decompressed stdout leaked into Output: %q", got)
	}
}

func TestExecuteExtractOutputHeaderNeverShowsPassword(t *testing.T) {
	tc := archive.ProbeToolchain()
	if !archive.FormatZip.Available(tc) {
		t.Skip("unzip not available")
	}
	if _, err := exec.LookPath("zip"); err != nil {
		t.Skip("zip not in PATH")
	}
	srcDir, destDir := t.TempDir(), t.TempDir()
	member := "lantern.txt"
	if err := os.WriteFile(filepath.Join(srcDir, member), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(srcDir, "orchard.zip")
	cmd := exec.Command("zip", "-q", "-P", "willow", archivePath, member)
	cmd.Dir = srcDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("cannot create encrypted archive: %v: %s", err, out)
	}
	plan, _, err := PlanExtract([]string{archivePath}, destDir, tc)
	if err != nil {
		t.Fatal(err)
	}
	var out cmdrun.CappedWriter
	out.SetMaxIfZero(cmdrun.MaxStreamBytes)
	plan.Output = &out
	plan.Password = func(_ context.Context, _ string, retry bool) (string, bool) {
		if !retry {
			return "meadow", true // wrong
		}
		return "willow", true
	}
	if done, err := ExecuteExtract(context.Background(), plan, nil); err != nil || done != 1 {
		t.Fatalf("done=%d err=%v", done, err)
	}
	got := string(out.Bytes())
	if n := strings.Count(got, "$ "); n != 3 { // no password, the wrong one, the right one
		t.Fatalf("got %d command headers, want 3: %q", n, got)
	}
	for _, secret := range []string{"willow", "meadow", " -P "} {
		if strings.Contains(got, secret) {
			t.Fatalf("output shows %q: %q", secret, got)
		}
	}
}

// TestExecuteExtractDeleteArchives: an archive is deleted only when all of it was extracted.
func TestExecuteExtractDeleteArchives(t *testing.T) {
	for _, tool := range []string{"zip", "unzip"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(tool + " not in PATH")
		}
	}
	tc := archive.ProbeToolchain()
	write := func(t *testing.T, path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tt := range []struct {
		name     string
		keep     bool   // option off
		existing string // destination file present beforehand
		corrupt  bool   // add a broken archive to the batch
		wantKept bool
		reason   string
	}{
		{name: "success"},
		{name: "option off", keep: true, wantKept: true},
		{name: "corrupt neighbour", corrupt: true},
		{name: "differing member present", existing: "grove/lantern.txt", wantKept: true, reason: ReasonArchiveKept},
		{name: "file member is a directory", existing: "grove/lantern.txt/pebble", wantKept: true, reason: ReasonArchiveKept},
		{name: "unrelated content", existing: "grove/heron.txt"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srcDir, destDir := t.TempDir(), t.TempDir()
			write(t, filepath.Join(srcDir, "grove", "lantern.txt"), "incoming")
			cmd := exec.Command("zip", "-qr", "orchard.zip", "grove")
			cmd.Dir = srcDir
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("zip: %v: %s", err, out)
			}
			good, broken := filepath.Join(srcDir, "orchard.zip"), filepath.Join(srcDir, "willow.zip")
			paths := []string{good}
			if tt.corrupt {
				write(t, broken, "not an archive")
				paths = []string{broken, good}
			}
			if tt.existing != "" {
				write(t, filepath.Join(destDir, tt.existing), "harbor")
			}
			plan, _, err := PlanExtract(paths, destDir, tc)
			if err != nil {
				t.Fatal(err)
			}
			plan.DeleteArchives = !tt.keep
			var reason string
			plan.OnItem = func(_ PlanItem, res ItemResult, r string) {
				if res == ItemDone {
					reason = r
				}
			}
			done, err := ExecuteExtract(context.Background(), plan, nil)
			if done != 1 || (err != nil) != tt.corrupt || reason != tt.reason {
				t.Fatalf("done=%d err=%v reason=%q", done, err, reason)
			}
			if _, err := os.Stat(good); (err == nil) != tt.wantKept {
				t.Fatalf("archive kept = %v, want %v", err == nil, tt.wantKept)
			}
			if tt.corrupt {
				if _, err := os.Stat(broken); err != nil {
					t.Fatalf("failed archive deleted: %v", err)
				}
			}
			if tt.existing != "" {
				if got, err := os.ReadFile(filepath.Join(destDir, tt.existing)); err != nil || string(got) != "harbor" {
					t.Fatalf("existing file = %q, %v", got, err)
				}
			}
		})
	}
	t.Run("skipped stream output", func(t *testing.T) {
		tc := requireGzipToolchain(t)
		srcDir, destDir := t.TempDir(), t.TempDir()
		src := filepath.Join(srcDir, "meadow.gz")
		writeGzipFile(t, src, "incoming")
		write(t, filepath.Join(destDir, "meadow"), "harbor")
		plan := ExtractPlan{
			Items:       []ExtractItem{{Path: src, Format: archive.FormatGz}},
			Destination: destDir, Toolchain: tc, DeleteArchives: true,
			Conflict: func(context.Context, string, string, FileConflictFacts) (ConflictResolution, error) {
				return ow(false), nil
			},
		}
		if done, err := ExecuteExtract(context.Background(), plan, nil); err != nil || done != 0 {
			t.Fatalf("done=%d err=%v", done, err)
		}
		if _, err := os.Stat(src); err != nil {
			t.Fatalf("skipped archive deleted: %v", err)
		}
	})
}

// TestExecuteExtractDeleteAfterWrongPassword: zip's password check passes a wrong password for
// about 1 in 256 members, so a rejected attempt leaves garbage files that the retry keeps. The
// archive is then the only good copy and must stay.
func TestExecuteExtractDeleteAfterWrongPassword(t *testing.T) {
	tc := archive.ProbeToolchain()
	if _, err := exec.LookPath("zip"); err != nil || !archive.FormatZip.Available(tc) {
		t.Skip("zip or unzip not in PATH")
	}
	srcDir, destDir := t.TempDir(), t.TempDir()
	const count = 3000
	for i := range count {
		if err := os.WriteFile(filepath.Join(srcDir, fmt.Sprintf("lantern%d.txt", i)), []byte("meadow"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	archivePath := filepath.Join(srcDir, "orchard.zip")
	cmd := exec.Command("zip", "-q", "-r", "-P", "willow", archivePath, ".")
	cmd.Dir = srcDir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("zip: %v: %s", err, out)
	}
	plan, _, err := PlanExtract([]string{archivePath}, destDir, tc)
	if err != nil {
		t.Fatal(err)
	}
	plan.DeleteArchives = true
	leftovers := 0
	plan.Password = func(_ context.Context, _ string, retry bool) (string, bool) {
		if !retry {
			return "harbor", true
		}
		entries, _ := os.ReadDir(destDir)
		leftovers = len(entries)
		return "willow", true
	}
	if _, err := ExecuteExtract(context.Background(), plan, nil); err != nil {
		t.Fatalf("ExecuteExtract: %v", err)
	}
	if leftovers == 0 {
		t.Skip("the rejected password left no files")
	}
	if _, err := os.Stat(archivePath); err != nil {
		t.Fatalf("archive deleted although %d garbage files were kept: %v", leftovers, err)
	}
}
