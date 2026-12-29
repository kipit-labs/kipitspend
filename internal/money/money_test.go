package money

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

// vectors are the cases web/src/lib/money.test.ts runs too: Go and TypeScript can't drift.
type vectors struct {
	Currencies map[string]int `json:"currencies"`
	Parse      []struct {
		In     string `json:"in"`
		Digits int    `json:"digits"`
		Out    int64  `json:"out"`
		Error  bool   `json:"error"`
	} `json:"parse"`
	Format []struct {
		Amount int64  `json:"amount"`
		Digits int    `json:"digits"`
		Out    string `json:"out"`
	} `json:"format"`
	Rates []struct {
		In string `json:"in"`
		OK bool   `json:"ok"`
	} `json:"rates"`
	Convert []struct {
		Amount int64  `json:"amount"`
		From   int    `json:"from"`
		To     int    `json:"to"`
		Rate   string `json:"rate"`
		Out    int64  `json:"out"`
	} `json:"convert"`
	Split []struct {
		Amount  int64   `json:"amount"`
		Weights []int64 `json:"weights"`
		Out     []int64 `json:"out"`
	} `json:"split"`
	Tiered []struct {
		Amount   int64     `json:"amount"`
		Brackets []Bracket `json:"brackets"`
		Out      int64     `json:"out"`
	} `json:"tiered"`
}

func load(t *testing.T) vectors {
	t.Helper()
	b, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestCurrencies(t *testing.T) {
	v := load(t)
	if len(v.Currencies) != len(currencies) {
		t.Errorf("%d currencies here, %d in the vectors", len(currencies), len(v.Currencies))
	}
	for code, want := range v.Currencies {
		if got, ok := Digits(code); !ok || got != want {
			t.Errorf("Digits(%s) = %d, %v; want %d", code, got, ok, want)
		}
	}
	if _, ok := Digits("XXX"); ok {
		t.Error("XXX is a currency")
	}
}

func TestParse(t *testing.T) {
	for _, c := range load(t).Parse {
		got, err := Parse(c.In, c.Digits)
		if c.Error != (err != nil) || (!c.Error && got != c.Out) {
			t.Errorf("Parse(%q, %d) = %d, %v", c.In, c.Digits, got, err)
		}
	}
}

func TestFormat(t *testing.T) {
	for _, c := range load(t).Format {
		if got := Format(c.Amount, c.Digits); got != c.Out {
			t.Errorf("Format(%d, %d) = %q, want %q", c.Amount, c.Digits, got, c.Out)
		}
	}
}

func TestRate(t *testing.T) {
	for _, c := range load(t).Rates {
		if _, err := ParseRate(c.In); (err == nil) != c.OK {
			t.Errorf("ParseRate(%q): %v", c.In, err)
		}
	}
}

func TestConvert(t *testing.T) {
	for _, c := range load(t).Convert {
		got, err := Convert(c.Amount, c.From, c.To, c.Rate)
		if err != nil || got != c.Out {
			t.Errorf("Convert(%d, %d, %d, %s) = %d, %v; want %d", c.Amount, c.From, c.To, c.Rate, got, err, c.Out)
		}
	}
	if _, err := Convert(100, 2, 2, "nope"); err == nil {
		t.Error("a bad rate converts")
	}
}

func TestSplitVectors(t *testing.T) {
	for _, c := range load(t).Split {
		if got := Split(c.Amount, c.Weights); !slices.Equal(got, c.Out) {
			t.Errorf("Split(%d, %v) = %v, want %v", c.Amount, c.Weights, got, c.Out)
		}
	}
}

// A split never loses or adds a minor unit, gives no part to a zero weight, stays within one unit of each part's exact
// share, and gives the same parts twice.
func TestSplitProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 20000 {
		amount := r.Int64N(MaxAmount) + 1
		weights := make([]int64, r.IntN(12)+1)
		for i := range weights {
			weights[i] = r.Int64N(5)
		}
		weights[r.IntN(len(weights))]++ // at least one weight
		parts := Split(amount, weights)
		var sum, total int64
		for i, p := range parts {
			sum += p
			total += weights[i]
			if weights[i] == 0 && p != 0 {
				t.Fatalf("Split(%d, %v) = %v: a zero weight got %d", amount, weights, parts, p)
			}
		}
		if sum != amount {
			t.Fatalf("Split(%d, %v) = %v adds to %d", amount, weights, parts, sum)
		}
		for i, p := range parts {
			// exact = amount × w / total; p is its floor or one more.
			lo := floorMulDiv(amount, weights[i], total)
			if p != lo && p != lo+1 {
				t.Fatalf("Split(%d, %v)[%d] = %d, exact floor %d", amount, weights, i, p, lo)
			}
		}
		if again := Split(amount, weights); !slices.Equal(again, parts) {
			t.Fatalf("Split(%d, %v) gave %v then %v", amount, weights, parts, again)
		}
	}
}

func TestTieredVectors(t *testing.T) {
	for _, c := range load(t).Tiered {
		if got := Tiered(c.Amount, c.Brackets); got != c.Out {
			t.Errorf("Tiered(%d, %v) = %d, want %d", c.Amount, c.Brackets, got, c.Out)
		}
	}
}

// A tiered part is between 0 and the amount, the whole amount at 100 % everywhere, and never drops when the amount
// grows.
func TestTieredProperties(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	for range 20000 {
		bs := make([]Bracket, r.IntN(5)+1)
		var upTo int64
		for i := range bs[:len(bs)-1] {
			upTo += r.Int64N(100000) + 1
			bs[i] = Bracket{UpTo: upTo, BP: r.Int64N(10001)}
		}
		bs[len(bs)-1].BP = r.Int64N(10001)
		amount := r.Int64N(MaxAmount) + 1
		got := Tiered(amount, bs)
		if got < 0 || got > amount {
			t.Fatalf("Tiered(%d, %v) = %d, out of 0..amount", amount, bs, got)
		}
		if next := Tiered(amount+1, bs); next < got {
			t.Fatalf("Tiered(%d, %v) = %d, then %d for one more", amount, bs, got, next)
		}
		all := slices.Clone(bs)
		for i := range all {
			all[i].BP = 10000
		}
		if whole := Tiered(amount, all); whole != amount {
			t.Fatalf("Tiered(%d, %v) at 100%% = %d", amount, all, whole)
		}
	}
}

// A balance may be below zero: a member's, or what is left in a pot.
func TestFormatNegative(t *testing.T) {
	for _, c := range []struct {
		amount int64
		digits int
		want   string
	}{{-5, 2, "-0.05"}, {-50, 2, "-0.50"}, {-1230, 2, "-12.30"}, {-1230, 0, "-1230"}, {-5, 3, "-0.005"}} {
		if got := Format(c.amount, c.digits); got != c.want {
			t.Errorf("Format(%d, %d) = %q, want %q", c.amount, c.digits, got, c.want)
		}
	}
}

// Parsing what Format wrote gives the amount back.
func TestFormatParseRoundTrip(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for range 5000 {
		amount, digits := r.Int64N(MaxAmount+1), r.IntN(4)
		if got, err := Parse(Format(amount, digits), digits); err != nil || got != amount {
			t.Fatalf("Parse(Format(%d, %d)) = %d, %v", amount, digits, got, err)
		}
	}
}

// A source's rate becomes one kipitspend takes, never through a float.
func TestRoundRate(t *testing.T) {
	for in, want := range map[string]string{"1.1958": "1.1958", "0.000011956": "0.000012", "1.1956e-05": "0.000012", "27822": "27822",
		"1.50": "1.5", "100": "100"} {
		if got, err := RoundRate(in); err != nil || got != want {
			t.Errorf("%s: %q, %v; want %s", in, got, err, want)
		}
	}
	for _, in := range []string{"", "x", "0", "-1", "0.0000001", "2000000000"} {
		if got, err := RoundRate(in); err == nil {
			t.Errorf("%q taken as %q", in, got)
		}
	}
}
