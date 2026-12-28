package email

import (
	"strings"
	"testing"
)

func TestRenderWelcome(t *testing.T) {
	_, text, body := RenderWelcome(WelcomeData{Name: `<b>Sari</b>`, WebOrigin: "https://sellon.id/"})

	for _, want := range []string{
		`href="https://sellon.id/dashboard"`,
		`href="https://sellon.id/#video"`,
		`src="https://sellon.id/home/intro-email.jpg"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("html is missing %s", want)
		}
	}
	if strings.Contains(body, "<b>Sari</b>") {
		t.Error("the user's name must be escaped")
	}
	if !strings.Contains(text, "https://sellon.id/#video") {
		t.Error("the plain-text part must link the video too")
	}

	if _, text, _ := RenderWelcome(WelcomeData{Name: "  "}); !strings.HasPrefix(text, "Halo!\n") {
		t.Errorf("no name should greet with a plain Halo!, got %q", text[:20])
	}
}
