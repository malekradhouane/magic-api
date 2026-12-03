package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"strings"
	"time"

	"github.com/malekradhouane/magic/pkg/interfaces"
)

func (os *OrderService) SetTrackingKey(key []byte) { os.trackingKey = key }

func (os *OrderService) trackingMAC(orderID, expiry string) string {
	h := hmac.New(sha256.New, os.trackingKey)
	h.Write([]byte("guest-order-v1|" + orderID + "|" + expiry))
	return base64.RawURLEncoding.EncodeToString(h.Sum(nil))
}

func (os *OrderService) GuestToken(order *interfaces.Order) string {
	if order.UserID != nil || len(os.trackingKey) < 32 {
		return ""
	}
	expiry := strconv.FormatInt(time.Now().Add(30*24*time.Hour).Unix(), 10)
	return expiry + "." + os.trackingMAC(order.ID.String(), expiry)
}

func (os *OrderService) ValidGuestToken(id, token string) bool {
	expiry, sig, ok := strings.Cut(token, ".")
	deadline, err := strconv.ParseInt(expiry, 10, 64)
	return len(os.trackingKey) >= 32 && ok && err == nil && time.Now().Unix() < deadline && hmac.Equal([]byte(sig), []byte(os.trackingMAC(id, expiry)))
}
