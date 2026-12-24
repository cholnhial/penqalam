package com.penqalam.kindle;

import android.util.Base64;
import java.io.IOException;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** One import: list the books, ask Penqalam which to read, then read and send them one by one, covers too. */
final class Sync {
    interface Progress { void at(int done, int total, int found); }

    static final class Result { int books, read, newBooks, added, updated, covers, found, failed; }

    private static final int BATCH = 200;
    private final Notebook notebook;
    private final Api api;
    private final Covers covers = new Covers();

    Sync(Notebook n, Api a) { notebook = n; api = a; }

    Result run(boolean everything, Progress progress) throws IOException, JSONException {
        Result r = new Result();
        JSONArray books = notebook.step("list", new JSONObject()).getJSONArray("books");
        r.books = books.length();
        if (r.books == 0) throw new IOException("no-books");
        JSONArray ask = new JSONArray();
        for (int i = 0; i < books.length(); i++) {
            JSONObject b = books.getJSONObject(i);
            ask.put(new JSONObject().put("asin", b.getString("asin")).put("annotated", b.getString("annotated")));
        }
        JSONObject plan = api.call("POST", "plan", new JSONObject().put("books", ask).put("all", everything));
        java.util.Set<String> read = strings(plan.getJSONArray("read")), covered = strings(plan.optJSONArray("covers"));
        java.util.Set<String> all = new java.util.HashSet<>(read);
        all.addAll(covered);

        progress.at(0, all.size(), 0);
        int inARow = 0;
        for (int i = 0; i < books.length(); i++) {
            JSONObject b = books.getJSONObject(i);
            String asin = b.getString("asin"), cover = String.valueOf(b.remove("cover"));
            if (!all.contains(asin)) continue;
            try {
                if (read.contains(asin)) {
                    book(b, r, () -> progress.at(r.read, all.size(), r.found));
                    inARow = 0;
                }
                if (covered.contains(asin) && cover(asin, cover)) r.covers++;
            } catch (Notebook.Unreadable e) {
                // One bad book shouldn't stop the rest. It isn't marked as read, so the next import tries it again.
                r.failed++;
                if (++inARow == 3) throw e;
            }
            r.read++;
            progress.at(r.read, all.size(), r.found);
        }
        api.call("POST", "done", new JSONObject().put("books", r.newBooks).put("highlights", r.added));
        return r;
    }

    /** Sends a book's cover. Without one the book keeps the cover it has, and the next import tries again. */
    private boolean cover(String asin, String url) throws IOException, JSONException {
        byte[] image = covers.get(url);
        Notebook.sleep(50); // also where Stop takes effect
        if (image == null) return false;
        try {
            api.call("POST", "covers", new JSONObject().put("asin", asin).put("image", Base64.encodeToString(image, Base64.NO_WRAP)));
            return true;
        } catch (Api.Refused e) { return false; } // not worth stopping the import for
    }

    private static java.util.Set<String> strings(JSONArray a) throws JSONException {
        java.util.Set<String> s = new java.util.HashSet<>();
        for (int i = 0; a != null && i < a.length(); i++) s.add(a.getString(i));
        return s;
    }

    private void book(JSONObject b, Result r, Runnable moved) throws IOException, JSONException {
        String token = "", limit = "";
        java.util.Set<String> seen = new java.util.HashSet<>();
        while (true) {
            JSONObject page = notebook.stepAgain("book", new JSONObject().put("asin", b.getString("asin")).put("token", token).put("limit", limit));
            String next = page.getString("next");
            boolean last = next.isEmpty() || !seen.add(next);
            JSONArray hs = page.getJSONArray("highlights");
            for (int from = 0; from == 0 || from < hs.length(); from += BATCH) {
                JSONArray some = new JSONArray();
                for (int i = from; i < Math.min(from + BATCH, hs.length()); i++) some.put(hs.get(i));
                JSONObject a = api.call("POST", "books", new JSONObject(b.toString()).put("highlights", some).put("last", last && from + BATCH >= hs.length()));
                if (a.optBoolean("newBook")) r.newBooks++;
                r.added += a.optInt("added");
                r.updated += a.optInt("updated");
                r.found += some.length();
                moved.run();
            }
            Notebook.sleep(250); // gently: one page at a time
            if (last) return;
            token = next;
            limit = page.getString("limit");
        }
    }
}
