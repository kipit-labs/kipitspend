package domain

import (
	"context"
	"io"
	"time"
)

// What a photo may be, at most: the bytes of its file as sent, and its size once decoded, which is what a browser
// needs memory for.
const (
	MaxPictureBytes  = 10 << 20
	MaxPictureSide   = 12_000
	MaxPicturePixels = 50_000_000
)

var (
	ErrInvalidPicture = Coded(ErrInvalid, "invalid_picture", "a photo is a whole JPEG, PNG, WebP or GIF file")
	// The translations of these two say the limits above: change them together.
	ErrPictureTooBig   = Coded(ErrInvalid, "picture_too_big", "a photo is 10 MB at most")
	ErrPictureTooLarge = Coded(ErrInvalid, "picture_too_large", "a photo is 50 megapixels and 12000 pixels a side at most")
)

// Picture is what a photo's file is. Type is its media type, one of JPEG, PNG, WebP and GIF, and Width and Height the
// size it shows at, all read from its bytes, never the client's word.
type Picture struct {
	Type   string `json:"type"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Receipt is the photo of an entry's receipt; its file is kept under ID, a new one for each photo.
type Receipt struct {
	ID string `json:"id"`
	Picture
}

// PictureStore keeps the photos' files.
type PictureStore interface {
	// Save keeps the picture r streams, without what its file says beside the picture (where and when it was taken, with
	// what, by whom): ErrInvalidPicture, ErrPictureTooBig or ErrPictureTooLarge when it can't be one.
	Save(ctx context.Context, id string, r io.Reader) (Picture, error)
	// Open is the file of picture id, to read while ctx lasts: ErrNotFound when there is none.
	Open(ctx context.Context, id string) (io.ReadSeekCloser, error)
	// Remove deletes the file of picture id, if there is one.
	Remove(ctx context.Context, id string) error
}

// MaxReceiptText is how many characters of a receipt's text are kept, at most.
const MaxReceiptText = 20_000

// ReceiptRepository keeps each entry's receipt, and which files no entry holds, for them to be removed: those of
// entries that went, whatever deleted them (the database's own triggers write them), and those being sent, until
// their entry has them. A deleted entry's waits ten minutes: PutEntry puts it back with the entry (Undo).
type ReceiptRepository interface {
	// Receipt is that of the space's entry, nil for none; ErrNotFound without the entry.
	Receipt(ctx context.Context, space, entry string) (*Receipt, error)
	// SetReceipt gives r, noted by AddLooseReceipt, to the space's entry, or takes its receipt away when nil. The
	// file of the one it had is to go.
	SetReceipt(ctx context.Context, space, entry string, r *Receipt) error
	// ReceiptText is what was read on the receipt of the space's entry, "" for nothing; ErrNotFound without the entry.
	ReceiptText(ctx context.Context, space, entry string) (string, error)
	// SetReceiptText keeps what was read on the receipt of id, with its key to search in (ReceiptKey): ErrNotFound when it
	// isn't the space's entry's. It goes with the receipt's file.
	SetReceiptText(ctx context.Context, space, entry, id, text, key string) error
	// AddLooseReceipt notes the file id before it is written: SetReceipt takes the note away, else the file is to go
	// from due on.
	AddLooseReceipt(ctx context.Context, id string, due time.Time) error
	// LooseReceipts are the files to remove by now, limit at most.
	LooseReceipts(ctx context.Context, limit int) ([]string, error)
	// ForgetLooseReceipts takes away the notes of files removed.
	ForgetLooseReceipts(ctx context.Context, ids []string) error
}
