package gitrepo

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/bionis-labs/silly-cone-valley/domain"
	"github.com/bionis-labs/silly-cone-valley/usecases/gate"
)

const (
	maxListingBytes = 64 << 20
	maxBatchHeader  = 128
)

func (g *Git) Listing(ctx context.Context, root string, commit domain.GitHash) (gate.Listing, error) {
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: cmp.Or(g.cutoff, maxListingBytes)}, "ls-tree", "-r", "-t", "-l", "-z", "--full-tree", commit.String())
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, gate.ErrTreeTooLarge
	}
	listing := gate.Listing{}
	for entry := range bytes.SplitSeq(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		meta, name, ok := strings.Cut(string(entry), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 4 {
			return nil, fmt.Errorf("gitrepo: unexpected ls-tree entry %q", entry)
		}
		id, err := domain.ParseGitHash(fields[2])
		if err != nil {
			return nil, fmt.Errorf("gitrepo: ls-tree entry %q: %w", entry, err)
		}
		size, _ := strconv.ParseInt(fields[3], 10, 64)
		listing[cleanPath([]byte(name))] = gate.Entry{Kind: entryKind(fields[0]), Size: size, ID: id}
	}
	return listing, nil
}

func entryKind(mode string) gate.EntryKind {
	switch mode {
	case "100644", "100755":
		return gate.EntryFile
	case "040000":
		return gate.EntryFolder
	case "120000":
		return gate.EntrySymlink
	case "160000":
		return gate.EntrySubmodule
	}
	return gate.EntryOther
}

func (g *Git) Contents(ctx context.Context, root string, files []gate.Entry) ([][]byte, error) {
	if len(files) == 0 {
		return nil, nil
	}
	ids := make([]string, len(files))
	limit := 0
	for i, file := range files {
		if file.Kind != gate.EntryFile {
			return nil, fmt.Errorf("%w: %s is not a regular file", domain.ErrInvalid, file.ID)
		}
		ids[i] = file.ID.String()
		limit += int(file.Size) + maxBatchHeader
	}
	out, truncated, err := g.run(ctx, invocation{dir: root, limit: limit, stdin: strings.Join(ids, "\n") + "\n"}, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, fmt.Errorf("gitrepo: a file grew while it was read")
	}
	reader := bufio.NewReader(bytes.NewReader(out))
	contents := make([][]byte, len(files))
	for i, file := range files {
		header, err := readBatchHeader(reader)
		if err != nil {
			return nil, err
		}
		if !header.found || header.oid != ids[i] || header.kind != "blob" || int64(header.size) != file.Size {
			return nil, fmt.Errorf("gitrepo: cat-file did not answer with the blob %s of %d bytes", ids[i], file.Size)
		}
		body := make([]byte, header.size+1)
		if _, err := io.ReadFull(reader, body); err != nil || body[header.size] != '\n' {
			return nil, fmt.Errorf("gitrepo: the blob %s ended early", ids[i])
		}
		contents[i] = body[:header.size]
	}
	return contents, nil
}
