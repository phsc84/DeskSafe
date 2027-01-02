package pdf

import "context"

// Plain writes a copy of in to out in which Ghostscript shows what other programs show: hidden layers stay hidden,
// the text of form fields is readable, no field is missing, it can write each mask, the notes are as PDF/A allows
// them, and it knows which letters the fonts show. written is false, and there is no copy, when nothing has to change.
// The letters are for Restore.
func Plain(ctx context.Context, in, out string) (written bool, letters Letters, err error) {
	pc, _, err := Read(ctx, in, plainConf)
	if err != nil {
		return false, nil, err
	}
	layers, err := plainLayers(ctx, pc)
	if err != nil {
		return false, nil, err
	}
	masks, err := plainMasks(pc)
	if err != nil {
		return false, nil, err
	}
	letters, tables, err := plainLetters(pc)
	if err != nil {
		return false, nil, err
	}
	notes, err := plainNotes(pc)
	if err != nil {
		return false, nil, err
	}
	edges, err := plainEdges(pc)
	if err != nil {
		return false, nil, err
	}
	fields, looks := plainText(pc), plainLooks(pc)
	attached := plainAttachments(pc)
	if !layers && !masks && !tables && !fields && !looks && !edges && !notes && !attached {
		return false, nil, nil
	}
	return true, letters, save(ctx, pc, out)
}
