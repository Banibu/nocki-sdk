package br.com.nocki.sdk;

/** Permission bit flags used in install URLs, roles, and command restrictions. */
public final class Permissions {
    public static final long SERVER_MANAGE  = 1L << 0;
    public static final long MEMBER_KICK    = 1L << 3;
    public static final long MEMBER_BAN     = 1L << 4;
    public static final long ROLE_MANAGE    = 1L << 5;
    public static final long CHANNEL_CREATE = 1L << 6;
    public static final long CHANNEL_MANAGE = 1L << 7;
    public static final long CHANNEL_DELETE = 1L << 8;
    public static final long CHANNEL_READ   = 1L << 9;
    public static final long CHANNEL_WRITE  = 1L << 10;
    public static final long MESSAGE_SEND   = 1L << 11;
    public static final long MESSAGE_MANAGE = 1L << 12;

    private Permissions() {}

    /** Combines multiple permission bits into one mask. */
    public static long combine(long... bits) {
        long mask = 0;
        for (long bit : bits) mask |= bit;
        return mask;
    }

    /** Checks whether a permission mask includes the given bit. */
    public static boolean has(long mask, long bit) {
        return (mask & bit) == bit;
    }
}
