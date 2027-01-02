package diagnostics

import (
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/internal/locale"
	"golang.org/x/text/language"
)

func TestNeoscriptSemanticDiagnosticCatalog(t *testing.T) {
	t.Parallel()

	seen := map[int32]bool{}
	for _, entry := range allMessages {
		message := *entry
		if message.Code() < 50200 || message.Code() > 50255 {
			continue
		}
		if seen[message.Code()] {
			t.Fatalf("duplicate semantic diagnostic code %d", message.Code())
		}
		seen[message.Code()] = true
		if message.Category() != CategoryError {
			t.Fatalf("semantic diagnostic %d is not an error", message.Code())
		}
		if strings.Contains(message.text, "Invalid neoscript input") || placeholderRegexp.MatchString(message.text) {
			t.Fatalf("semantic diagnostic %d requires an English explanation argument", message.Code())
		}
		for _, tag := range []language.Tag{language.Und, language.German} {
			if got := Localize(locale.Locale(tag), nil, message.Key()); got != message.text {
				t.Fatalf("diagnostic %d did not round-trip through its localization key: %q", message.Code(), got)
			}
		}
	}
	if len(seen) != 56 {
		t.Fatalf("got %d dedicated semantic diagnostics, want 56", len(seen))
	}

	for _, test := range []struct {
		message *Message
		code    int32
		text    string
	}{
		{Do_requires_a_synchronous_arrow_with_one_Bind_parameter, 50201, "Do requires a synchronous arrow with one Bind parameter."},
		{Index_extensions_cannot_be_assignment_update_or_delete_targets, 50211, "Index extensions cannot be assignment, update, or delete targets."},
		{TailRec_Colon_async_and_generator_functions_are_not_supported, 50233, "TailRec: async and generator functions are not supported."},
	} {
		if test.message.Code() != test.code || test.message.Localize(locale.Locale(language.Und)) != test.text {
			t.Fatalf("unexpected diagnostic: %d %q", test.message.Code(), test.message.text)
		}
	}

	if got := Invalid_neoscript_input_Colon_0.Localize(locale.Locale(language.Und), "config.json: unexpected input"); got != "Invalid neoscript input: config.json: unexpected input" {
		t.Fatalf("external-input diagnostic changed: %q", got)
	}
}
