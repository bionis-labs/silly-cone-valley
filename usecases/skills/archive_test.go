package skills_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/skills"
)

const commitA = "0123456789abcdef0123456789abcdef01234567"

type entry struct {
	name string
	kind byte
	data string
	link string
}

func file(name, data string) entry { return entry{name: name, kind: tar.TypeReg, data: data} }

func archiveOf(t *testing.T, commit string, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zipped := gzip.NewWriter(&buf)
	w := tar.NewWriter(zipped)
	if commit != "" {
		require.NoError(t, w.WriteHeader(&tar.Header{Typeflag: tar.TypeXGlobalHeader, Name: "pax_global_header", PAXRecords: map[string]string{"comment": commit}}))
	}
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.kind, Mode: 0o644, Linkname: e.link}
		if e.kind == tar.TypeReg {
			h.Size = int64(len(e.data))
		}
		require.NoError(t, w.WriteHeader(h))
		if e.kind == tar.TypeReg {
			_, err := w.Write([]byte(e.data))
			require.NoError(t, err)
		}
	}
	require.NoError(t, w.Close())
	require.NoError(t, zipped.Close())
	return buf.Bytes()
}

func paths(files []domain.SkillFileData) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

func TestExtractSkill_TakesOnlyTheFilesUnderThePathAndTheCommitOfTheHeader(t *testing.T) {
	data := archiveOf(t, commitA,
		file("repo-"+commitA+"/README.md", "top"),
		file("repo-"+commitA+"/skills/a/SKILL.md", md("a", "d", "body")),
		file("repo-"+commitA+"/skills/a/references/x.md", "ref"),
		file("repo-"+commitA+"/skills/b/SKILL.md", md("b", "d", "other")),
	)

	got, err := skills.ExtractSkill(data, "skills/a")

	require.NoError(t, err)
	require.Equal(t, []string{"SKILL.md", "references/x.md"}, paths(got.Files))
	require.Equal(t, commitA, got.Commit)
	require.Empty(t, got.Notes)
}

func TestExtractSkill_APathOfDotTakesTheWholeRepositoryTop(t *testing.T) {
	data := archiveOf(t, commitA, file("r/SKILL.md", md("a", "d", "b")), file("r/scripts/run.sh", "echo"))

	got, err := skills.ExtractSkill(data, ".")

	require.NoError(t, err)
	require.Equal(t, []string{"SKILL.md", "scripts/run.sh"}, paths(got.Files))
}

func TestExtractSkill_RefusesAnArchiveWhoseNamesLeaveTheirFolder(t *testing.T) {
	for name, entryName := range map[string]string{
		"parent":    "r/skills/a/../../../etc/passwd",
		"absolute":  "/etc/passwd",
		"parent2":   "r/../x",
		"backslash": "r\\skills\\a",
	} {
		t.Run(name, func(t *testing.T) {
			data := archiveOf(t, commitA, file("r/skills/a/SKILL.md", "x"), file(entryName, "evil"))

			_, err := skills.ExtractSkill(data, "skills/a")

			require.ErrorIs(t, err, domain.ErrInvalid)
			require.ErrorContains(t, err, "leaves its own folder")
		})
	}
}

func TestExtractSkill_LeavesOutLinksAndSpecialFilesWithAReasonAndNeverFollowsThem(t *testing.T) {
	data := archiveOf(t, commitA,
		file("r/s/SKILL.md", md("a", "d", "b")),
		entry{name: "r/s/soft", kind: tar.TypeSymlink, link: "/etc/passwd"},
		entry{name: "r/s/hard", kind: tar.TypeLink, link: "r/s/SKILL.md"},
		entry{name: "r/s/dev", kind: tar.TypeChar},
		entry{name: "r/s/pipe", kind: tar.TypeFifo},
		file("r/s/.hidden", "h"),
	)

	got, err := skills.ExtractSkill(data, "s")

	require.NoError(t, err)
	require.Equal(t, []string{"SKILL.md"}, paths(got.Files))
	require.Len(t, got.Notes, 5)
	require.Contains(t, strings.Join(got.Notes, "\n"), "soft: is a link or a special file")
	require.Contains(t, strings.Join(got.Notes, "\n"), "hard: is a link or a special file")
	require.Contains(t, strings.Join(got.Notes, "\n"), ".hidden: is hidden")
}

func TestExtractSkill_KeepsAFileOverTheShownLimitWholeSoTheParserCanKeepItUnshown(t *testing.T) {
	big := strings.Repeat("a", domain.MaxSkillFileBytes*3)
	data := archiveOf(t, commitA, file("r/s/SKILL.md", md("a", "d", "b")), file("r/s/big.md", big))

	got, err := skills.ExtractSkill(data, "s")

	require.NoError(t, err)
	require.Len(t, got.Files[1].Data, len(big))
	pkg, err := domain.ParseSkillIn("s", got.Files)
	require.NoError(t, err)
	require.Empty(t, pkg.Skipped())
	require.Contains(t, pkg.Files()[1].Unshown, "is over 256 KB")
}

func TestExtractSkill_RefusesAFolderWithMoreFilesThanASkillHas(t *testing.T) {
	entries := []entry{file("r/s/SKILL.md", md("a", "d", "b"))}
	for i := range domain.MaxSkillFiles + 1 {
		entries = append(entries, file("r/s/f"+strings.Repeat("x", i+1), "x"))
	}

	_, err := skills.ExtractSkill(archiveOf(t, commitA, entries...), "s")

	require.ErrorIs(t, err, domain.ErrTooLarge)
}

func TestExtractSkill_AMissingPathIsNotFoundAndAFolderWithNoSkillFileParsesToARefusal(t *testing.T) {
	data := archiveOf(t, commitA, file("r/s/notes.md", "n"))

	_, err := skills.ExtractSkill(data, "elsewhere")
	require.ErrorIs(t, err, domain.ErrNotFound)

	got, err := skills.ExtractSkill(data, "s")
	require.NoError(t, err)
	_, err = domain.ParseSkillIn("s", got.Files)
	require.ErrorContains(t, err, "SKILL.md")
}

func TestExtractSkill_ARepositoryThatIsNotAGzipTarIsRefused(t *testing.T) {
	_, err := skills.ExtractSkill([]byte("not an archive"), "s")

	require.ErrorIs(t, err, domain.ErrInvalid)
}

func TestSkillFolders_ListsEveryVisibleFolderThatHoldsASkillFile(t *testing.T) {
	data := archiveOf(t, commitA,
		file("r/SKILL.md", "root"),
		file("r/skills/b/SKILL.md", "b"),
		file("r/skills/a/SKILL.md", "a"),
		file("r/.hidden/SKILL.md", "h"),
		file("r/docs/readme.md", "d"),
		entry{name: "r/link/SKILL.md", kind: tar.TypeSymlink, link: "x"},
	)

	folders, commit, err := skills.SkillFolders(data)

	require.NoError(t, err)
	require.Equal(t, []string{".", "skills/a", "skills/b"}, folders)
	require.Equal(t, commitA, commit)
}
