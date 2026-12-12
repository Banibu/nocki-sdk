package br.com.nocki.sdk;

import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.KeyFactory;
import java.security.PublicKey;
import java.security.spec.X509EncodedKeySpec;
import java.util.HexFormat;

/** Checks the Ed25519 signature Nocki puts on every delivery. */
public final class Signature {
    private Signature() {}

    /** Maximum age of a delivery: a captured delivery cannot be replayed later. */
    public static final long MAX_TIMESTAMP_AGE_SECONDS = 5 * 60;

    // SubjectPublicKeyInfo header for a raw 32-byte Ed25519 key.
    private static final byte[] X509_PREFIX = HexFormat.of().parseHex("302a300506032b6570032100");

    /** The public key in hex, as the portal shows it. */
    public static PublicKey parsePublicKey(String hexKey) {
        byte[] raw;
        try {
            raw = HexFormat.of().parseHex(hexKey.trim());
        } catch (IllegalArgumentException e) {
            throw new IllegalArgumentException("nocki: invalid public key (expected 64 hex characters)", e);
        }
        if (raw.length != 32) {
            throw new IllegalArgumentException("nocki: invalid public key (expected 64 hex characters)");
        }
        byte[] encoded = new byte[X509_PREFIX.length + raw.length];
        System.arraycopy(X509_PREFIX, 0, encoded, 0, X509_PREFIX.length);
        System.arraycopy(raw, 0, encoded, X509_PREFIX.length, raw.length);
        try {
            return KeyFactory.getInstance("Ed25519").generatePublic(new X509EncodedKeySpec(encoded));
        } catch (GeneralSecurityException e) {
            throw new IllegalArgumentException("nocki: invalid public key", e);
        }
    }

    /** Ed25519 over timestamp + body, and a recent timestamp. Every bot must check this. */
    public static boolean verify(PublicKey publicKey, String timestamp, byte[] body, String signatureHex) {
        return verify(publicKey, timestamp, body, signatureHex, System.currentTimeMillis() / 1000);
    }

    static boolean verify(PublicKey publicKey, String timestamp, byte[] body, String signatureHex, long nowSeconds) {
        if (timestamp == null || signatureHex == null) return false;
        long seconds;
        byte[] signature;
        try {
            seconds = Long.parseLong(timestamp);
            signature = HexFormat.of().parseHex(signatureHex);
        } catch (IllegalArgumentException e) {
            return false;
        }
        long age = nowSeconds - seconds;
        if (age > MAX_TIMESTAMP_AGE_SECONDS || age < -60 || signature.length != 64) return false;
        byte[] stamp = timestamp.getBytes(StandardCharsets.UTF_8);
        byte[] signed = new byte[stamp.length + body.length];
        System.arraycopy(stamp, 0, signed, 0, stamp.length);
        System.arraycopy(body, 0, signed, stamp.length, body.length);
        try {
            java.security.Signature verifier = java.security.Signature.getInstance("Ed25519");
            verifier.initVerify(publicKey);
            verifier.update(signed);
            return verifier.verify(signature);
        } catch (GeneralSecurityException e) {
            return false;
        }
    }
}
