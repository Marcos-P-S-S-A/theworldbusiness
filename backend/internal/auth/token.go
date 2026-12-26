package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

const emissorToken = "theworldbusiness"

// ErrTokenInvalido indica assinatura, formato, emissor ou validade incorretos.
var ErrTokenInvalido = errors.New("auth: token invalido")

// Claims são as informações embutidas no access token (JWT HS256).
type Claims struct {
	Sub       string `json:"sub"`
	Email     string `json:"email"`
	Papel     string `json:"papel"`
	EmitidoEm int64  `json:"iat"`
	ExpiraEm  int64  `json:"exp"`
	Emissor   string `json:"iss"`
}

type cabecalhoJWT struct {
	Algoritmo string `json:"alg"`
	Tipo      string `json:"typ"`
}

func assinar(segredo, dados string) string {
	mac := hmac.New(sha256.New, []byte(segredo))
	mac.Write([]byte(dados))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// EmitirAccessToken gera um JWT HS256 de vida curta para o usuário.
func EmitirAccessToken(segredo string, u Usuario, agora time.Time, ttl time.Duration) (string, time.Time, error) {
	if segredo == "" {
		return "", time.Time{}, errors.New("auth: segredo vazio")
	}
	expiraEm := agora.Add(ttl)
	cabecalho, err := json.Marshal(cabecalhoJWT{Algoritmo: "HS256", Tipo: "JWT"})
	if err != nil {
		return "", time.Time{}, err
	}
	carga, err := json.Marshal(Claims{
		Sub:       u.ID,
		Email:     u.Email,
		Papel:     u.Papel,
		EmitidoEm: agora.Unix(),
		ExpiraEm:  expiraEm.Unix(),
		Emissor:   emissorToken,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	dados := base64.RawURLEncoding.EncodeToString(cabecalho) + "." + base64.RawURLEncoding.EncodeToString(carga)
	return dados + "." + assinar(segredo, dados), expiraEm, nil
}

// VerificarAccessToken valida assinatura, algoritmo, emissor e expiração.
func VerificarAccessToken(segredo, token string, agora time.Time) (Claims, error) {
	var claims Claims
	partes := strings.Split(token, ".")
	if len(partes) != 3 || segredo == "" {
		return claims, ErrTokenInvalido
	}

	cabecalhoBruto, err := base64.RawURLEncoding.DecodeString(partes[0])
	if err != nil {
		return claims, ErrTokenInvalido
	}
	var cabecalho cabecalhoJWT
	if err := json.Unmarshal(cabecalhoBruto, &cabecalho); err != nil || cabecalho.Algoritmo != "HS256" || cabecalho.Tipo != "JWT" {
		return claims, ErrTokenInvalido
	}

	esperada := assinar(segredo, partes[0]+"."+partes[1])
	if !hmac.Equal([]byte(esperada), []byte(partes[2])) {
		return claims, ErrTokenInvalido
	}

	cargaBruta, err := base64.RawURLEncoding.DecodeString(partes[1])
	if err != nil {
		return claims, ErrTokenInvalido
	}
	if err := json.Unmarshal(cargaBruta, &claims); err != nil {
		return claims, ErrTokenInvalido
	}
	if claims.Sub == "" || claims.Emissor != emissorToken {
		return claims, ErrTokenInvalido
	}
	if agora.Unix() >= claims.ExpiraEm {
		return claims, ErrTokenInvalido
	}
	return claims, nil
}
