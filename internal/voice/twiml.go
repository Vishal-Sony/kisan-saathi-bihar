package voice

import (
	"encoding/xml"
	"net/http"
)

// Minimal TwiML types. encoding/xml escapes all text, so speech from the
// caller or the AI can never inject markup into the response.

type response struct {
	XMLName xml.Name `xml:"Response"`
	Verbs   []any
}

type say struct {
	XMLName  xml.Name `xml:"Say"`
	Language string   `xml:"language,attr"`
	Text     string   `xml:",chardata"`
}

type gather struct {
	XMLName       xml.Name `xml:"Gather"`
	Input         string   `xml:"input,attr"`
	Action        string   `xml:"action,attr"`
	Method        string   `xml:"method,attr"`
	Language      string   `xml:"language,attr"`
	SpeechTimeout string   `xml:"speechTimeout,attr"`
	Hints         string   `xml:"hints,attr,omitempty"`
	Say           say
}

type dial struct {
	XMLName xml.Name `xml:"Dial"`
	Number  string   `xml:",chardata"`
}

type redirect struct {
	XMLName xml.Name `xml:"Redirect"`
	Method  string   `xml:"method,attr"`
	URL     string   `xml:",chardata"`
}

type hangup struct {
	XMLName xml.Name `xml:"Hangup"`
}

const lang = "en-IN"

func sayText(text string) say { return say{Language: lang, Text: text} }

func ask(action, prompt, hints string) gather {
	return gather{Input: "speech", Action: action, Method: "POST", Language: lang, SpeechTimeout: "auto", Hints: hints, Say: sayText(prompt)}
}

func writeTwiML(w http.ResponseWriter, verbs ...any) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	_, _ = w.Write([]byte(xml.Header))
	_ = xml.NewEncoder(w).Encode(response{Verbs: verbs})
}
