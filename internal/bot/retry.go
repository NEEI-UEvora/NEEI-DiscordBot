package bot

import (
	"net/http"
)

// maxBadGatewayRetries é o número de vezes que repetimos um pedido que recebeu um 502
const maxBadGatewayRetries = 3

// retryTransport repete os pedidos que recebem um 502, uma falha momentânea do Discord que o disgo não repete
type retryTransport struct {
	next http.RoundTripper
}

func (t retryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	res, err := t.next.RoundTrip(req)
	for range maxBadGatewayRetries {
		if err != nil || res.StatusCode != http.StatusBadGateway {
			break
		}

		// O corpo já foi lido na tentativa anterior, por isso precisamos de um novo
		retry := req.Clone(req.Context())
		if req.GetBody != nil {
			body, bodyErr := req.GetBody()
			if bodyErr != nil {
				break
			}
			retry.Body = body
		}
		_ = res.Body.Close()
		res, err = t.next.RoundTrip(retry)
	}
	return res, err
}
