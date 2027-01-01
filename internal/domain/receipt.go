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

// MaxReceipts is how many photos an entry has, at most: the pages of a long receipt.
const MaxReceipts = 5

// ErrReceiptsFull says MaxReceipts, as its translations do: change them together.
var ErrReceiptsFull = Coded(ErrConflict, "receipts_full", "an entry has 5 photos at most")

// Receipt is a photo of an entry's receipt; its file is kept under ID, a new one for each photo.
type Receipt struct {
	ID string `json:"id"`
	// Key is a ULID of the sender's, "" for none: sent again with it, the photo isn't added twice.
	Key string `json:"key,omitempty"`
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

// Article is a line of a receipt: what was bought, or a discount, its Amount then below zero. Quantity and Price are in
// thousandths, as 0,450 kg at 0,655 each need, zero when not known; Amount is in minor units.
type Article struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity,omitempty"`
	Price    int64  `json:"price,omitempty"`
	Amount   int64  `json:"amount"`
}

// ReceiptText is what was read on a photo, "" for nothing. Articles are those a person corrected, nil while they are what
// Text says: none of them is not nil, but empty.
type ReceiptText struct {
	Text     string    `json:"text"`
	Articles []Article `json:"articles"`
}

// ReceiptRepository keeps the photos of each entry's receipt, and which files no entry holds, for them to be removed: those of
// entries that went, whatever deleted them (the database's own triggers write them), and those being sent, until
// their entry has them. A deleted entry's wait ten minutes: PutEntry puts them back with the entry (Undo).
type ReceiptRepository interface {
	// Receipts are the photos of the space's entry, in the order they were added; ErrNotFound without the entry.
	Receipts(ctx context.Context, space, entry string) ([]Receipt, error)
	// AddReceipt gives r, noted by AddLooseReceipt, to the space's entry, after those it has, and returns it: or the one
	// of its key the entry has already, r's file then staying to go. ErrReceiptsFull past MaxReceipts.
	AddReceipt(ctx context.Context, space, entry string, r Receipt) (Receipt, error)
	// RemoveReceipt takes the photo of id away from the space's entry, if it has it: its file is to go. ErrNotFound
	// without the entry.
	RemoveReceipt(ctx context.Context, space, entry, id string) error
	// ReceiptText is what was read on the photo of id; ErrNotFound when it isn't the space's entry's.
	ReceiptText(ctx context.Context, space, entry, id string) (ReceiptText, error)
	// SetReceiptText keeps what was read on the photo of id, with its key to search in (ReceiptKey): ErrNotFound when it
	// isn't the space's entry's. It goes with the photo's file.
	SetReceiptText(ctx context.Context, space, entry, id, text, key string) error
	// SetArticles keeps the articles of the photo of id with its text: ErrNotFound when it isn't the space's entry's, or
	// has no text.
	SetArticles(ctx context.Context, space, entry, id string, as []Article) error
	// AddLooseReceipt notes the file id before it is written: AddReceipt takes the note away, else the file is to go
	// from due on.
	AddLooseReceipt(ctx context.Context, id string, due time.Time) error
	// LooseReceipts are the files to remove by now, limit at most.
	LooseReceipts(ctx context.Context, limit int) ([]string, error)
	// ForgetLooseReceipts takes away the notes of files removed.
	ForgetLooseReceipts(ctx context.Context, ids []string) error
}
