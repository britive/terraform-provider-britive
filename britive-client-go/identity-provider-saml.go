package britive

import (
	"bytes"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
)

// UploadIdentityProviderSAMLMetadata - Uploads the SAML metadata XML of a SAML
// identity provider as a multipart form with a single "file" part.
func (c *Client) UploadIdentityProviderSAMLMetadata(identityProviderID string, metadataXML string) error {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", `form-data; name="file"; filename="metadata.xml"`)
	partHeader.Set("Content-Type", "text/xml")
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		return err
	}
	if _, err := part.Write([]byte(metadataXML)); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest("PATCH", fmt.Sprintf("%s/identity-providers/%s/saml-metadata", c.APIBaseURL, identityProviderID), bytes.NewReader(body.Bytes()))
	if err != nil {
		return err
	}

	_, err = c.doWithContentType(req, writer.FormDataContentType())
	if errors.Is(err, ErrNoContent) {
		return nil
	}
	return err
}
