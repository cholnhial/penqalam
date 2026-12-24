package com.penqalam.kindle;

import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Rect;
import android.graphics.Paint;
import android.net.Uri;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.HttpURLConnection;
import java.net.URL;

/** Downloads the covers the notebook page shows. Call it off the main thread. */
final class Covers {
    private static final String[] HOSTS = {"media-amazon.com", "ssl-images-amazon.com", "images-amazon.com"};
    private static final int WIDTH = 600, HEIGHT = 900, SMALLEST = 50;
    private static final int MOST_IN = 5 << 20, MOST_OUT = 300 << 10; // the server takes 300 KB
    private int unreachable;

    /** The cover as a JPEG, or null when there is none to be had. */
    byte[] get(String url) {
        if (url.isEmpty() || unreachable >= 3) return null; // the image host is down: don't hold up the import
        // Amazon names the size in the address (…._SY160.jpg) and serves others on request.
        String larger = url.replaceFirst("\\._[^/]*\\.([a-z]+)$", "._SY" + HEIGHT + "_.$1");
        byte[] image = fetch(larger);
        return image != null || larger.equals(url) ? image : fetch(url);
    }

    private static boolean allowed(Uri u) {
        if (!Config.FAKE_AMAZON.isEmpty() && u.toString().startsWith(Config.FAKE_AMAZON + "/")) return true;
        String h = u.getHost();
        if (!"https".equals(u.getScheme()) || h == null) return false;
        for (String s : HOSTS) if (h.equals(s) || h.endsWith("." + s)) return true;
        return false;
    }

    private byte[] fetch(String url) {
        if (!allowed(Uri.parse(url))) return null;
        HttpURLConnection c = null;
        try {
            c = (HttpURLConnection) new URL(url).openConnection(); // has none of the WebView's cookies
            c.setConnectTimeout(10000);
            c.setReadTimeout(10000);
            c.setInstanceFollowRedirects(false);
            int status = c.getResponseCode();
            unreachable = 0;
            if (status != 200) return null;
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            try (InputStream in = c.getInputStream()) {
                byte[] buf = new byte[16384];
                for (int n; (n = in.read(buf)) > 0; ) {
                    out.write(buf, 0, n);
                    if (out.size() > MOST_IN) return null;
                }
            }
            return jpeg(out.toByteArray());
        } catch (IOException e) {
            unreachable++;
            return null;
        } finally {
            if (c != null) c.disconnect();
        }
    }

    /** Any image as a JPEG of at most 600x900; null for Amazon's one-pixel stand-in or a broken file. */
    private static byte[] jpeg(byte[] data) {
        BitmapFactory.Options o = new BitmapFactory.Options();
        o.inJustDecodeBounds = true;
        BitmapFactory.decodeByteArray(data, 0, data.length, o);
        if (Math.min(o.outWidth, o.outHeight) < SMALLEST) return null;
        o.inJustDecodeBounds = false;
        o.inSampleSize = 1;
        while (o.outWidth / (o.inSampleSize * 2) >= WIDTH && o.outHeight / (o.inSampleSize * 2) >= HEIGHT) o.inSampleSize *= 2;
        Bitmap in = BitmapFactory.decodeByteArray(data, 0, data.length, o);
        if (in == null) return null;
        double scale = Math.min(1, Math.min(WIDTH / (double) in.getWidth(), HEIGHT / (double) in.getHeight()));
        int w = (int) Math.round(in.getWidth() * scale), h = (int) Math.round(in.getHeight() * scale);
        if (Math.min(w, h) < SMALLEST) return null;
        Bitmap page = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888);
        Canvas canvas = new Canvas(page);
        canvas.drawColor(Color.WHITE); // JPEG has no transparency
        canvas.drawBitmap(in, null, new Rect(0, 0, w, h), new Paint(Paint.FILTER_BITMAP_FLAG));
        for (int quality = 88; quality >= 40; quality -= 16) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            page.compress(Bitmap.CompressFormat.JPEG, quality, out);
            if (out.size() <= MOST_OUT) return out.toByteArray();
        }
        return null;
    }
}
