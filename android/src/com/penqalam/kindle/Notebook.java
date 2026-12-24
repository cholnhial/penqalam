package com.penqalam.kindle;

import android.app.Activity;
import android.webkit.CookieManager;
import android.webkit.WebResourceRequest;
import android.webkit.WebResourceError;
import android.webkit.WebSettings;
import android.webkit.WebStorage;
import android.webkit.WebView;
import android.webkit.WebViewClient;
import java.io.IOException;
import java.io.InputStream;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import org.json.JSONException;
import org.json.JSONObject;
import org.json.JSONTokener;

/**
 * Amazon's Kindle notebook, in a WebView. The reader signs in on Amazon's own page; the app never
 * looks at what is typed, and gives Amazon's pages no way to call into it.
 */
final class Notebook {
    interface Listener {
        void needsSignIn();
        void ready();
        void refused();
        void failed(String message);
    }

    /** Amazon's answer couldn't be read; the message says why. */
    static final class Unreadable extends IOException {
        Unreadable(String why) { super(why); }
    }

    /** Amazon wants the reader to sign in again. */
    static final class SignedOut extends IOException {}

    /** Amazon showed its refusal notice. */
    static final class NotAllowed extends IOException {}

    final WebView web;
    private final Activity activity;
    private final Listener listener;
    private int site;
    private Runnable signedOut; // set while signing out
    private int signOutStep;

    Notebook(Activity a, Listener l) {
        activity = a;
        listener = l;
        web = new WebView(a);
        WebSettings s = web.getSettings(); // the user agent stays as it is: this app isn't disguised as Chrome
        s.setJavaScriptEnabled(true);
        s.setDomStorageEnabled(true);
        s.setAllowFileAccess(false);
        s.setAllowContentAccess(false);
        s.setGeolocationEnabled(false);
        web.setWebViewClient(new WebViewClient() {
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) {
                return r.isForMainFrame() && !Sites.allowed(r.getUrl()); // nothing but Amazon
            }
            @Override public void onReceivedError(WebView v, WebResourceRequest r, WebResourceError e) {
                if (r.isForMainFrame() && signedOut == null) listener.failed("Couldn't reach Amazon. Check your connection and try again.");
            }
            @Override public void onPageFinished(WebView v, String url) { finished(url); }
        });
    }

    void open(int site) {
        this.site = site;
        web.loadUrl(Sites.notebook(site));
    }

    private void finished(String url) {
        if (signedOut != null) { signOutFinished(url); return; }
        if (!Sites.allowed(android.net.Uri.parse(url))) return;
        // Amazon's notice to automated visitors. Stop there: it isn't ours to get around.
        web.evaluateJavascript("/unauthorized AI agent|violates Amazon.s Conditions/i.test(document.body?document.body.innerText:'')", r -> {
            if ("true".equals(r)) listener.refused();
            else if (Sites.isNotebook(site, url)) { CookieManager.getInstance().flush(); listener.ready(); }
            else listener.needsSignIn();
        });
    }

    /** Runs a step of assets/reader.js and waits for its answer. Call it off the main thread. */
    JSONObject step(String name, JSONObject args) throws IOException {
        String script;
        try (InputStream in = activity.getAssets().open("reader.js")) { script = Api.text(in); }
        eval("if(!window.__pq){" + script + "}window.__pq.start(" + JSONObject.quote(name) + "," + args + ")");
        long end = System.currentTimeMillis() + 90_000;
        while (System.currentTimeMillis() < end) {
            sleep(120);
            Object v = eval("window.__pq?window.__pq.take():'gone'");
            if (v == JSONObject.NULL) continue;
            if ("gone".equals(v)) throw new SignedOut();
            try {
                JSONObject a = new JSONObject(String.valueOf(v));
                if ("signed-out".equals(a.optString("error"))) throw new SignedOut();
                if ("refused".equals(a.optString("error"))) throw new NotAllowed();
                if (a.has("error")) throw new Unreadable(a.getString("error"));
                return a.getJSONObject("ok");
            } catch (JSONException e) { throw new Unreadable("unknown-page"); }
        }
        throw new Unreadable("slow");
    }

    /** A step that is tried again if Amazon is slow or the connection drops for a moment. */
    JSONObject stepAgain(String name, JSONObject args) throws IOException {
        for (int left = 2; ; left--) {
            try { return step(name, args); } catch (Unreadable e) {
                if (left == 0 || e.getMessage().equals("unknown-page")) throw e;
                sleep((3 - left) * 2000L);
            }
        }
    }

    private Object eval(String js) throws IOException {
        CompletableFuture<String> f = new CompletableFuture<>();
        activity.runOnUiThread(() -> web.evaluateJavascript(js, f::complete));
        try { return new JSONTokener(f.get(30, TimeUnit.SECONDS)).nextValue(); }
        catch (InterruptedException e) { throw new IOException("stopped"); }
        catch (Exception e) { throw new Unreadable("slow"); }
    }

    static void sleep(long ms) throws IOException {
        try { Thread.sleep(ms); } catch (InterruptedException e) { throw new IOException("stopped"); }
    }

    /** Signs out of Amazon, then deletes everything this app kept of it. done gets whether Amazon confirmed. */
    void signOut(int site, java.util.function.Consumer<Boolean> done) {
        this.site = site;
        boolean[] over = {false};
        java.util.function.Consumer<Boolean> end = ok -> {
            if (over[0]) return;
            over[0] = true;
            signedOut = null;
            web.stopLoading();
            web.loadUrl("about:blank");
            web.clearCache(true);
            web.clearHistory();
            wipe(() -> done.accept(ok));
        };
        signedOut = () -> end.accept(true);
        signOutStep = 0;
        web.loadUrl(Sites.signOut(site));
        web.postDelayed(() -> end.accept(false), 25_000);
    }

    /** Deletes Amazon's cookies and storage from this app. */
    static void wipe(Runnable done) {
        WebStorage.getInstance().deleteAllData();
        CookieManager.getInstance().removeAllCookies(x -> { CookieManager.getInstance().flush(); done.run(); });
    }

    private void signOutFinished(String url) {
        if (signOutStep == 0) {
            signOutStep = 1;
            web.postDelayed(() -> { if (signedOut != null) { signOutStep = 2; web.loadUrl(Sites.notebook(site)); } }, 1200);
        } else if (signOutStep == 2 && Sites.isSignIn(url)) signedOut.run();
    }
}
