// Package secrets provides envelope encryption for API keys and other
// sensitive values persisted in MongoDB.
//
// MVP uses LocalKMS backed by SHIPYARD_AES_KEY (a base64-encoded 32-byte
// master key). Production should swap LocalKMS for AWS KMS without changing
// call sites: implement the KMS interface with AWS Encrypt/Decrypt on data keys.
//
// Plaintext secrets must never be stored; only EncryptedBlob values belong
// in the database.
package secrets
