package br.com.nocki.sdk;

import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Base64;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;

/**
 * A tiny WebSocket server standing in for Nocki's gateway (the JDK has a
 * WebSocket client but no server). First connection: HELLO, READY, an event
 * and RECONNECT. Second: closes with 4004 (invalid token).
 */
final class TestWebSocketServer implements AutoCloseable {
    final List<String> firsts = new CopyOnWriteArrayList<>();
    private final ServerSocket socket;
    private final Thread thread;

    TestWebSocketServer() throws IOException {
        socket = new ServerSocket(0, 10, InetAddress.getLoopbackAddress());
        thread = new Thread(this::serve, "test-ws");
        thread.setDaemon(true);
        thread.start();
    }

    int port() {
        return socket.getLocalPort();
    }

    private void serve() {
        int connection = 0;
        while (!socket.isClosed()) {
            try (Socket client = socket.accept()) {
                connection++;
                InputStream in = client.getInputStream();
                OutputStream out = client.getOutputStream();
                handshake(in, out);
                writeText(out, "{\"op\":10,\"d\":{\"heartbeat_interval\":60000}}");
                firsts.add(readText(in));
                if (connection == 1) {
                    writeText(out, "{\"op\":0,\"t\":\"READY\",\"s\":\"1-0\",\"d\":{\"session_id\":\"sess\"}}");
                    writeText(out, "{\"op\":0,\"t\":\"MESSAGE_CREATE\",\"s\":\"2-0\",\"d\":{\"content\":\"hi\"}}");
                    writeText(out, "{\"op\":7,\"d\":null}");
                    readUntilClose(in);
                } else {
                    writeClose(out, 4004, "token");
                    readUntilClose(in);
                }
            } catch (IOException e) {
                // socket closed by the test or the client went away
            }
        }
    }

    private static void handshake(InputStream in, OutputStream out) throws IOException {
        String key = null;
        StringBuilder line = new StringBuilder();
        while (true) {
            int c = in.read();
            if (c < 0) throw new IOException("closed during handshake");
            if (c == '\n') {
                String header = line.toString().trim();
                line.setLength(0);
                if (header.isEmpty()) break;
                if (header.toLowerCase().startsWith("sec-websocket-key:")) key = header.substring(18).trim();
            } else {
                line.append((char) c);
            }
        }
        String accept;
        try {
            byte[] sha = MessageDigest.getInstance("SHA-1")
                    .digest((key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11").getBytes(StandardCharsets.US_ASCII));
            accept = Base64.getEncoder().encodeToString(sha);
        } catch (Exception e) {
            throw new IOException(e);
        }
        out.write(("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
                + "Sec-WebSocket-Accept: " + accept + "\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
        out.flush();
    }

    private static void writeFrame(OutputStream out, int opcode, byte[] payload) throws IOException {
        out.write(0x80 | opcode);
        if (payload.length < 126) {
            out.write(payload.length);
        } else {
            out.write(126);
            out.write(payload.length >> 8);
            out.write(payload.length & 0xFF);
        }
        out.write(payload);
        out.flush();
    }

    private static void writeText(OutputStream out, String text) throws IOException {
        writeFrame(out, 0x1, text.getBytes(StandardCharsets.UTF_8));
    }

    private static void writeClose(OutputStream out, int code, String reason) throws IOException {
        byte[] why = reason.getBytes(StandardCharsets.UTF_8);
        byte[] payload = new byte[2 + why.length];
        payload[0] = (byte) (code >> 8);
        payload[1] = (byte) (code & 0xFF);
        System.arraycopy(why, 0, payload, 2, why.length);
        writeFrame(out, 0x8, payload);
    }

    /** Reads one client frame (always masked). Returns the opcode and fills the payload. */
    private static int readFrame(InputStream raw, ByteArrayOutputStream payload) throws IOException {
        DataInputStream in = new DataInputStream(raw);
        int first = in.readUnsignedByte();
        int second = in.readUnsignedByte();
        long length = second & 0x7F;
        if (length == 126) length = in.readUnsignedShort();
        else if (length == 127) length = in.readLong();
        byte[] mask = new byte[4];
        in.readFully(mask);
        byte[] data = new byte[(int) length];
        in.readFully(data);
        for (int i = 0; i < data.length; i++) data[i] ^= mask[i % 4];
        payload.write(data);
        return first & 0x0F;
    }

    private static String readText(InputStream in) throws IOException {
        while (true) {
            ByteArrayOutputStream payload = new ByteArrayOutputStream();
            int opcode = readFrame(in, payload);
            if (opcode == 0x1) return payload.toString(StandardCharsets.UTF_8);
            if (opcode == 0x8) throw new IOException("client closed");
        }
    }

    private static void readUntilClose(InputStream in) throws IOException {
        while (true) {
            ByteArrayOutputStream payload = new ByteArrayOutputStream();
            if (readFrame(in, payload) == 0x8) return;
        }
    }

    @Override
    public void close() throws IOException {
        socket.close();
    }
}
