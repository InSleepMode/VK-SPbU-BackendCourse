package docs

import "testing"

func TestSwaggerDocs(t *testing.T) {
	if SwaggerInfo == nil {
		t.Fatal("SwaggerInfo should not be nil")
	}
	if doc := SwaggerInfo.ReadDoc(); doc == "" {
		t.Fatal("expected non-empty swagger specification")
	}
}
