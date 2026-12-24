package com.penqalam.kindle;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import org.json.JSONException;
import org.json.JSONObject;

/** Penqalam's import API. Call it off the main thread. */
final class Api {
    /** The server's answer to a request it refused; code is its error code. */
    static final class Refused extends IOException {
        final String code;
        Refused(String code, String message) { super(message); this.code = code; }
    }

    volatile String token = "";

    static String newToken() {
        byte[] b = new byte[32];
        new java.security.SecureRandom().nextBytes(b);
        StringBuilder s = new StringBuilder();
        for (byte x : b) s.append(String.format("%02x", x));
        return s.toString();
    }

    JSONObject call(String method, String path, JSONObject body) throws IOException {
        // The phone may lose the connection for a moment. Every request is safe to send again: the
        // server knows what it has, and linking twice with the same token gives the same answer.
        for (int left = 3; ; left--) {
            try {
                return once(method, path, body);
            } catch (Refused e) {
                if (!e.code.equals("busy") || left == 0) throw e;
            } catch (IOException e) {
                if (left == 0) throw new IOException("Couldn't reach Penqalam. Check your connection and try again.");
            }
            try { Thread.sleep((4 - left) * 2000L); } catch (InterruptedException e) { throw new IOException("Stopped."); }
        }
    }

    private JSONObject once(String method, String path, JSONObject body) throws IOException {
        HttpURLConnection c = (HttpURLConnection) new URL(Config.SERVER + "/api/kindle/app/" + path).openConnection();
        try {
            c.setRequestMethod(method);
            c.setConnectTimeout(15000);
            c.setReadTimeout(30000);
            c.setInstanceFollowRedirects(false);
            c.setRequestProperty("X-Kindle-App", String.valueOf(Config.VERSION));
            if (!token.isEmpty()) c.setRequestProperty("Authorization", "Bearer " + token);
            if (body != null) {
                byte[] b = body.toString().getBytes(StandardCharsets.UTF_8);
                c.setRequestProperty("Content-Type", "application/json");
                c.setDoOutput(true);
                c.setFixedLengthStreamingMode(b.length);
                c.getOutputStream().write(b);
            }
            int status = c.getResponseCode();
            JSONObject out = new JSONObject();
            try (InputStream in = status < 400 ? c.getInputStream() : c.getErrorStream()) {
                if (in != null && status != 204) out = new JSONObject(text(in));
            } catch (JSONException e) {
                if (status < 400) throw new IOException("Unexpected answer");
            }
            if (status == 429 || status >= 500) throw new Refused("busy", "Penqalam is busy. Try again in a few minutes.");
            if (status >= 300) throw new Refused(out.optString("error", "unknown"), out.optString("message", "Something went wrong. Try again in a moment."));
            return out;
        } finally {
            c.disconnect();
        }
    }

    static String text(InputStream in) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        for (int n; (n = in.read(buf)) > 0; ) out.write(buf, 0, n);
        return out.toString("UTF-8");
    }
}
