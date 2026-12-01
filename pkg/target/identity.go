/*
 * Copyright 2026 The Trickster Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package target

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"path"
	"slices"
	"time"
)

const (
	// an identity is made for one run of one target, and a day outlasts any run
	identityLife = 24 * time.Hour
	// identityLead backdates an identity, for a proxy whose clock runs behind this machine's
	identityLead    = time.Hour
	authoritySerial = 1
	leafSerial      = 2

	pemCertificate = "CERTIFICATE"
	pemPrivateKey  = "PRIVATE KEY"
	certFileName   = "cert.pem"
	keyFileName    = "key.pem"
	bundleFileName = "both.pem"
)

// identity is a throwaway certificate authority and the certificate it issued for one target's
// TLS listener. The authority's key is discarded, so nothing else can ever be issued under it.
type identity struct {
	// cert is the target's certificate followed by its authority's, and key its private key
	cert, key []byte
	// roots trusts the authority and nothing else
	roots *x509.CertPool
}

// newIdentity issues a certificate valid for the given DNS names and IP addresses.
func newIdentity(names []string, now time.Time) (*identity, error) {
	authorityKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	authority := certificate(authoritySerial, "Mecone throwaway authority", now)
	authority.IsCA, authority.BasicConstraintsValid, authority.KeyUsage = true, true, x509.KeyUsageCertSign
	authorityDER, err := x509.CreateCertificate(rand.Reader, authority, authority, &authorityKey.PublicKey, authorityKey)
	if err != nil {
		return nil, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	leaf := certificate(leafSerial, "Mecone target", now)
	leaf.KeyUsage, leaf.ExtKeyUsage = x509.KeyUsageDigitalSignature, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	leaf.DNSNames, leaf.IPAddresses = splitNames(names)
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, authority, &leafKey.PublicKey, authorityKey)
	if err != nil {
		return nil, err
	}
	return assemble(authorityDER, leafDER, leafKey)
}

func certificate(serial int64, name string, now time.Time) *x509.Certificate {
	return &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    now.Add(-identityLead),
		NotAfter:     now.Add(identityLife),
	}
}

// splitNames sorts what a certificate is valid for into host names and addresses.
func splitNames(names []string) (dns []string, ips []net.IP) {
	for _, name := range names {
		if ip := net.ParseIP(name); ip != nil {
			ips = append(ips, ip)
			continue
		}
		dns = append(dns, name)
	}
	return dns, ips
}

func assemble(authorityDER, leafDER []byte, leafKey *ecdsa.PrivateKey) (*identity, error) {
	keyDER, err := x509.MarshalPKCS8PrivateKey(leafKey)
	if err != nil {
		return nil, err
	}
	authority, err := x509.ParseCertificate(authorityDER)
	if err != nil {
		return nil, err
	}
	id := &identity{
		cert:  append(pemBlock(pemCertificate, leafDER), pemBlock(pemCertificate, authorityDER)...),
		key:   pemBlock(pemPrivateKey, keyDER),
		roots: x509.NewCertPool(),
	}
	id.roots.AddCert(authority)
	return id, nil
}

func pemBlock(kind string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
}

// issued is what a target with a TLS listener is given: its variables with the certificate's
// files named, those files ready to be put where it reads them, and the trust that verifies it.
type issued struct {
	vars  Vars
	files []rendered
	roots *x509.CertPool
}

// withIdentity issues a certificate for a target with a TLS listener, to be read from dir. A
// target with no TLS listener gets its variables back and nothing else.
func (v Vars) withIdentity(dir string, names []string, now time.Time) (issued, error) {
	if v.TLSPort == none {
		return issued{vars: v}, nil
	}
	id, err := newIdentity(names, now)
	if err != nil {
		return issued{vars: v}, err
	}
	named := v
	named.TLSCertFile, named.TLSKeyFile, named.TLSBundleFile = path.Join(dir, certFileName), path.Join(dir, keyFileName), path.Join(dir, bundleFileName)
	files := []rendered{
		{target: named.TLSCertFile, content: id.cert},
		{target: named.TLSKeyFile, content: id.key},
		{target: named.TLSBundleFile, content: slices.Concat(id.cert, id.key)},
	}
	return issued{vars: named, files: files, roots: id.roots}, nil
}
