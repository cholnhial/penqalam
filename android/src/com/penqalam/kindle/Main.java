package com.penqalam.kindle;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.view.WindowInsets;
import android.view.WindowManager;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ProgressBar;
import android.widget.ScrollView;
import android.widget.TextView;
import java.io.IOException;
import java.text.NumberFormat;
import org.json.JSONException;
import org.json.JSONObject;

/** The app's one screen: link, sign in to Amazon, import, done. */
public final class Main extends Activity implements Notebook.Listener {
    private SharedPreferences saved;
    private final Api api = new Api();
    private Notebook notebook;
    private FrameLayout root;
    private LinearLayout panel;
    private ScrollView cover;
    private ProgressBar bar;
    private TextView count, detail;
    private Thread work;
    private boolean opening;    // waiting for the notebook, or for the reader to sign in
    private boolean everything; // read every book again, not only the changed ones
    private boolean signedInAgain;
    private boolean leaving; // signing out of Amazon
    /** What this screen is busy with. Android may rebuild the screen at any time (a new theme or
     *  WebView, say), and the new one carries on with it. */
    private java.util.function.Consumer<Main> resume;

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        saved = getSharedPreferences("app", MODE_PRIVATE);
        api.token = saved.getString("token", "");
        @SuppressWarnings("unchecked") java.util.function.Consumer<Main> before = (java.util.function.Consumer<Main>) getLastNonConfigurationInstance();
        if (before == null && saved.getBoolean("leaving", false)) {
            Notebook.wipe(() -> {});
            saved.edit().remove("leaving").apply();
        }
        notebook = new Notebook(this, this);
        root = new FrameLayout(this);
        root.setBackgroundColor(getColor(R.color.paper));
        root.addView(notebook.web);
        cover = new ScrollView(this);
        cover.setFillViewport(true);
        cover.setClickable(true);
        cover.setBackgroundColor(getColor(R.color.paper));
        panel = new LinearLayout(this);
        panel.setOrientation(LinearLayout.VERTICAL);
        panel.setGravity(Gravity.CENTER);
        panel.setPadding(dp(28), dp(32), dp(28), dp(32));
        cover.addView(panel);
        root.addView(cover);
        setContentView(root);
        if (Build.VERSION.SDK_INT >= 30) {
            getWindow().setDecorFitsSystemWindows(false);
            root.setOnApplyWindowInsetsListener((v, in) -> {
                Insets i = in.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                v.setPadding(i.left, i.top, i.right, i.bottom);
                return WindowInsets.CONSUMED;
            });
        }
        // A link that was already used isn't used again when Android brings the app back.
        if (before != null) before.accept(this);
        else if (state != null || !link(getIntent())) home();
    }

    @Override public Object onRetainNonConfigurationInstance() { return resume; }

    @Override protected void onNewIntent(Intent i) {
        super.onNewIntent(i);
        if (busy() || leaving) return; // finish the import that is running first
        link(i);
    }

    @Override protected void onDestroy() {
        if (work != null) work.interrupt();
        notebook.web.destroy();
        super.onDestroy();
    }

    @Override public void onBackPressed() {
        if (leaving) return; // a few seconds, and it must finish
        if (busy()) {
            new AlertDialog.Builder(this).setMessage("Stop importing? What's already imported stays in Penqalam.")
                .setPositiveButton("Stop", (d, w) -> { if (work != null) work.interrupt(); }).setNegativeButton("Keep going", null).show();
        } else if (opening) {
            if (notebook.web.canGoBack() && cover.getVisibility() != View.VISIBLE) notebook.web.goBack(); else home();
        } else super.onBackPressed();
    }

    private boolean busy() { return work != null && work.isAlive(); }

    // ---- Linking to a Penqalam account

    /** Handles penqalamkindle://link?code=… from Penqalam's Settings. */
    private boolean link(Intent i) {
        Uri u = i == null ? null : i.getData();
        String code = u != null && "penqalamkindle".equals(u.getScheme()) ? u.getQueryParameter("code") : null;
        if (code == null || code.isEmpty() || (i.getFlags() & Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY) != 0) return false;
        Api fresh = new Api();
        String token = Api.newToken();
        connect(fresh, code, token);
        return true;
    }

    private void connect(Api fresh, String code, String token) {
        resume = m -> m.connect(fresh, code, token);
        opening = false;
        waiting("Connecting to Penqalam");
        run(() -> {
            String email = fresh.call("POST", "link", new JSONObject().put("code", code).put("token", token)).getString("email");
            fresh.token = token;
            ui(() -> {
                if (email.equals(saved.getString("email", ""))) { keep(fresh.token, email); start(false); }
                else confirm(fresh, email);
            });
        }, () -> connect(fresh, code, token));
    }

    /** Anyone can send a link, so the reader checks whose library the notes will go to. */
    private void confirm(Api fresh, String email) {
        resume = m -> m.confirm(fresh, email);
        screen("Import into this account?", "Your Kindle books, highlights and notes will be added to the Penqalam library of:");
        TextView who = text(email, 17, R.color.ink);
        who.setTypeface(Typeface.DEFAULT_BOLD);
        primary("Yes, continue", () -> { keep(fresh.token, email); home(); });
        secondary("No, that isn't me", () -> {
            waiting("Cancelling");
            run(() -> {
                try { fresh.call("DELETE", "link", null); } catch (IOException e) { /* the token is thrown away here anyway */ }
                ui(this::home);
            }, null);
        });
    }

    private void keep(String token, String email) {
        api.token = token;
        saved.edit().putString("token", token).putString("email", email).apply();
    }

    // ---- Screens

    private void home() {
        resume = null;
        opening = false;
        if (api.token.isEmpty()) {
            screen("Start from Penqalam", "Open Penqalam on this phone, go to Settings, then Kindle, and tap Sync Kindle. That connects this app to your library.");
            primary("Open Penqalam", this::openPenqalam);
            return;
        }
        screen("Import from Kindle", saved.contains("amazon")
            ? "Brings in books with new highlights and notes since last time."
            : "You sign in on Amazon's own page. Your password stays between you and Amazon; Penqalam never sees it.");
        text("Into " + saved.getString("email", ""), 15, R.color.muted);
        primary("Import from Kindle", () -> start(false));
        secondary("Amazon site: " + Sites.ALL[site()][0], this::chooseSite);
        link("Read every book again", () -> start(true));
        link("Disconnect Kindle", this::disconnect);
    }

    private int site() {
        String s = saved.getString("site", "");
        for (int i = 0; i < Sites.ALL.length; i++) if (Sites.ALL[i][0].equals(s)) return i;
        return Sites.guess();
    }

    private void chooseSite() {
        new AlertDialog.Builder(this).setTitle("Where do you buy Kindle books?").setSingleChoiceItems(Sites.names(), site(), (d, n) -> {
            saved.edit().putString("site", Sites.ALL[n][0]).apply();
            d.dismiss();
            home();
        }).show();
    }

    private void problem(String title, String what, Runnable again) {
        resume = null;
        opening = false;
        screen(title, what);
        if (again != null) primary("Try again", again);
        secondary("Back", this::home);
    }

    // ---- Importing

    private void start(boolean everything) {
        resume = m -> m.start(everything);
        this.everything = everything;
        signedInAgain = false;
        openNotebook();
    }

    private void openNotebook() {
        opening = true;
        waiting("Opening your Kindle notes");
        notebook.open(site());
    }

    @Override public void needsSignIn() {
        if (opening) uncover();
    }

    @Override public void refused() {
        problem("Amazon said no", "Amazon showed a notice refusing access to your notes from this app, so it stopped. Anything already imported stays in Penqalam.", null);
    }

    @Override public void failed(String message) {
        if (opening) problem("Couldn't open Amazon", message, this::openNotebook);
    }

    @Override public void ready() {
        if (!opening) return;
        opening = false;
        saved.edit().putBoolean("amazon", true).putString("site", Sites.ALL[site()][0]).apply();
        reading();
        run(() -> {
            try {
                Sync.Result r = new Sync(notebook, api).run(everything, (done, total, found) -> ui(() -> progress(done, total, found)));
                ui(() -> finished(r));
            } catch (Notebook.SignedOut e) {
                // Amazon ended the session. Show its sign-in page once, then import again.
                if (signedInAgain) throw new Notebook.Unreadable("signed-out");
                signedInAgain = true;
                ui(this::openNotebook);
            }
        }, () -> start(everything));
    }

    private void reading() {
        screen("Reading your Kindle notes", null);
        bar = new ProgressBar(this, null, android.R.attr.progressBarStyleHorizontal);
        bar.setProgressDrawable(getDrawable(R.drawable.progress));
        bar.setIndeterminateTintList(getColorStateList(R.color.pen));
        bar.setIndeterminate(true);
        add(bar, dp(10), 20);
        count = text("Finding your books", 17, R.color.ink);
        count.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        detail = text("Keep this open.", 15, R.color.muted);
        getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON); // reading stops when the phone sleeps
    }

    private void progress(int done, int total, int found) {
        if (!busy() || total == 0) return;
        bar.setIndeterminate(false);
        bar.setMax(total);
        bar.setProgress(done, true);
        count.setText(done + " of " + many(total, "book"));
        detail.setText(many(found, "highlight") + " so far. Keep this open.");
    }

    private void finished(Sync.Result r) {
        resume = m -> m.finished(r);
        boolean none = r.newBooks == 0 && r.added == 0 && r.updated == 0 && r.covers == 0;
        String what = r.newBooks > 0 ? "Added " + many(r.newBooks, "book") + " and " + many(r.added, "highlight") + "."
            : r.added > 0 ? "Added " + many(r.added, "highlight") + "." : none ? "There was nothing new on your Kindle." : "";
        if (r.updated > 0) what = (what + " Updated " + many(r.updated, "highlight") + " you changed on Kindle.").trim();
        if (r.covers > 0 && r.newBooks == 0) what = (what + " Updated " + many(r.covers, "cover") + ".").trim();
        if (r.failed > 0) what += "\n\n" + many(r.failed, "book") + " couldn't be read this time. Import again to retry.";
        screen(none && r.failed == 0 ? "You're up to date" : "Import finished", what);
        primary("Open Penqalam", this::openPenqalam);
        secondary("Done", this::home);
    }

    private void disconnect() {
        new AlertDialog.Builder(this).setTitle("Disconnect Kindle?")
            .setMessage("This signs the app out of Amazon and unlinks it from Penqalam. Everything already imported stays in your library.")
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Disconnect", (d, w) -> {
                int site = site();
                Api old = new Api();
                old.token = api.token;
                forget();
                // If the app is closed before this ends, the next start finishes deleting (onCreate).
                saved.edit().putBoolean("leaving", true).commit();
                leave(site, old);
            }).show();
    }

    private void leave(int site, Api old) {
        resume = m -> m.leave(site, old);
        leaving = true;
        waiting("Signing out of Amazon");
        notebook.signOut(site, confirmed -> run(() -> {
            boolean unlinked = true;
            try { old.call("DELETE", "link", null); }
            catch (IOException e) { unlinked = e instanceof Api.Refused && ((Api.Refused) e).code.equals("not_linked"); }
            boolean gone = unlinked;
            ui(() -> {
                leaving = false;
                resume = null;
                saved.edit().remove("leaving").apply();
                screen("Kindle disconnected", (confirmed ? "This app is signed out of Amazon."
                    : "Everything this app kept has been deleted, but Amazon didn't confirm the sign-out. To be sure, check your devices in your Amazon account under Login & security.")
                    + (gone ? "" : "\n\nPenqalam couldn't be reached. To finish, tap Unlink the app in Penqalam's Settings."));
                primary("Done", this::finishAndRemoveTask);
            });
        }, null));
    }

    private void forget() {
        api.token = "";
        saved.edit().clear().apply();
    }

    private void openPenqalam() {
        try { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(Config.SERVER + "/library"))); }
        catch (android.content.ActivityNotFoundException e) { problem("No browser found", "Open penqalam.com in a browser on this phone.", null); }
    }

    // ---- Work off the main thread

    private interface Job { void run() throws IOException, JSONException; }

    /** again: what Try again does if the job fails, or null for no such button. */
    private void run(Job job, Runnable again) {
        work = new Thread(() -> {
            try { job.run(); }
            catch (Exception e) { ui(() -> explain(e, again)); }
        });
        work.start();
    }

    private void explain(Exception e, Runnable again) {
        if (e instanceof Notebook.NotAllowed) refused();
        else if (e instanceof Api.Refused) {
            String code = ((Api.Refused) e).code;
            if (code.equals("not_linked")) forget();
            problem(code.equals("update_required") ? "Update needed" : code.equals("not_linked") || code.equals("bad_code") ? "Not connected" : "Couldn't import", e.getMessage(),
                code.equals("busy") ? again : null);
        } else if (e instanceof Notebook.Unreadable) {
            problem("Couldn't read your notes", "Amazon's page wasn't what this app expected, or it was too slow. What was already imported is safe.", again);
        } else {
            String m = String.valueOf(e.getMessage());
            boolean stopped = e.getMessage() != null && m.toLowerCase().startsWith("stopped");
            boolean noBooks = "no-books".equals(m);
            problem(stopped ? "Import stopped" : noBooks ? "No books found" : "Couldn't import",
                stopped ? "What was already imported is in Penqalam. Import again to carry on."
                    : noBooks ? "Amazon listed no books with highlights for this account. If you buy books on another Amazon site, choose it and try again."
                    : e instanceof IOException && e.getMessage() != null ? m : "Something went wrong. Try again in a moment.",
                noBooks ? null : again);
        }
    }

    private void ui(Runnable r) { runOnUiThread(() -> { if (!isDestroyed()) r.run(); }); }

    // ---- Small view helpers

    private void uncover() {
        cover.setVisibility(View.GONE);
        notebook.web.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
        notebook.web.requestFocus();
    }

    /** Starts a new screen. It covers Amazon's page, which carries on underneath. */
    private void screen(String title, String what) {
        getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        android.view.inputmethod.InputMethodManager keys = getSystemService(android.view.inputmethod.InputMethodManager.class);
        keys.hideSoftInputFromWindow(root.getWindowToken(), 0);
        notebook.web.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
        cover.setVisibility(View.VISIBLE);
        cover.scrollTo(0, 0);
        panel.removeAllViews();
        ImageView logo = new ImageView(this);
        logo.setImageResource(R.drawable.symbol);
        add(logo, dp(72), 0);
        TextView t = text(title, 26, R.color.ink);
        t.setTypeface(Typeface.create(Typeface.SERIF, Typeface.BOLD));
        if (Build.VERSION.SDK_INT >= 28) t.setAccessibilityHeading(true);
        if (what != null) text(what, 16, R.color.muted);
    }

    private void waiting(String what) {
        screen(what, null);
        ProgressBar p = new ProgressBar(this);
        p.setIndeterminateTintList(getColorStateList(R.color.pen));
        add(p, dp(40), 20);
    }

    private TextView text(String s, int size, int color) {
        TextView t = new TextView(this);
        t.setText(s);
        t.setTextSize(size);
        t.setTextColor(getColor(color));
        t.setGravity(Gravity.CENTER);
        t.setLineSpacing(0, 1.2f);
        add(t, ViewGroup.LayoutParams.WRAP_CONTENT, 14);
        return t;
    }

    private void primary(String s, Runnable r) { button(s, R.drawable.primary, R.color.on_accent, 28, r); }
    private void secondary(String s, Runnable r) { button(s, R.drawable.outline, R.color.ink, 12, r); }
    private void link(String s, Runnable r) { button(s, 0, R.color.pen, 6, r); }

    private void button(String s, int back, int color, int above, Runnable r) {
        Button b = new Button(this);
        b.setText(s);
        b.setAllCaps(false);
        b.setTextSize(16);
        b.setTextColor(getColor(color));
        b.setStateListAnimator(null);
        if (back != 0) b.setBackgroundResource(back); else b.setBackgroundColor(0);
        b.setMinHeight(dp(50));
        b.setOnClickListener(v -> r.run());
        add(b, ViewGroup.LayoutParams.WRAP_CONTENT, above);
    }

    private void add(View v, int height, int above) {
        LinearLayout.LayoutParams l = new LinearLayout.LayoutParams(Math.min(dp(420), getResources().getDisplayMetrics().widthPixels - dp(56)), height);
        l.topMargin = dp(above);
        panel.addView(v, l);
    }

    private int dp(int n) { return Math.round(n * getResources().getDisplayMetrics().density); }

    private static String many(int n, String what) { return NumberFormat.getIntegerInstance().format(n) + " " + what + (n == 1 ? "" : "s"); }
}
