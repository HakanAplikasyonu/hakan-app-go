package tenant

import (
	"fmt"
	"strings"
	"testing"
)

func TestValidateDocRequestTemplates(t *testing.T) {
	t.Parallel()
	many := make([]string, 31)
	for i := range many {
		many[i] = `{"title":"Şablon"}`
	}
	cases := map[string]bool{
		`{}`:                             true,
		`{"doc_request_channels":false}`: true,
		`{"doc_request_templates":null}`: true,
		`{"doc_request_templates":[]}`:   true,
		`{"doc_request_templates":[{"title":"Kira faturası {{month}}","note":"PDF yeterli","due_days":5}]}`: true,
		`{"doc_request_templates":[{"title":"Kasa"}]}`:                                                      true,
		`{"doc_request_templates":"x"}`:                                                                     false,
		`{"doc_request_templates":[{"title":"  "}]}`:                                                        false,
		`{"doc_request_templates":[{"title":"A","due_days":0}]}`:                                            false,
		`{"doc_request_templates":[{"title":"A","due_days":91}]}`:                                           false,
		`{"doc_request_templates":[{"title":"A","extra":1}]}`:                                               false,
		`{"doc_request_templates":[{"title":"` + strings.Repeat("ş", 201) + `"}]}`:                          false,
		`{"doc_request_templates":[{"title":"A","note":"` + strings.Repeat("n", 1001) + `"}]}`:              false,
		fmt.Sprintf(`{"doc_request_templates":[%s]}`, strings.Join(many, ",")):                              false,
	}
	for in, ok := range cases {
		err := validateDocRequestTemplates([]byte(in))
		if (err == nil) != ok {
			t.Errorf("%.80s: err = %v, want ok = %v", in, err, ok)
		}
	}
}
