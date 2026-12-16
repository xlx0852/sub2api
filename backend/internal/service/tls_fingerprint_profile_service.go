package service

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
)

// TLSFingerprintProfileService TLS 指纹模板管理服务（模板管理面已退役，保留运行时解析占位）。
type TLSFingerprintProfileService struct{}

// NewTLSFingerprintProfileService creates the retired TLS fingerprint profile service.
func NewTLSFingerprintProfileService() *TLSFingerprintProfileService {
	return &TLSFingerprintProfileService{}
}

// ResolveTLSProfile resolves the built-in TLS profile when an account enables TLS fingerprinting.
func (s *TLSFingerprintProfileService) ResolveTLSProfile(account *Account) *tlsfingerprint.Profile {
	if account == nil || !account.IsTLSFingerprintEnabled() {
		return nil
	}
	return &tlsfingerprint.Profile{Name: "Built-in Default (Node.js 24.x)"}
}
