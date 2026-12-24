package com.penqalam.kindle;

import android.net.Uri;
import java.util.Locale;

/** The Amazon sites with a Kindle notebook, and which pages the app may open. */
final class Sites {
    /** Domain, and the first part of its notebook's address. */
    static final String[][] ALL = {
        {"amazon.com", "read"}, {"amazon.com.au", "read"}, {"amazon.co.uk", "read"}, {"amazon.ca", "read"}, {"amazon.in", "read"},
        {"amazon.de", "lesen"}, {"amazon.fr", "lire"}, {"amazon.es", "leer"}, {"amazon.it", "leggi"}, {"amazon.nl", "lezen"}, {"amazon.co.jp", "read"}, {"amazon.com.br", "ler"}, {"amazon.com.mx", "leer"},
    };

    static String[] names() {
        String[] n = new String[ALL.length];
        for (int i = 0; i < n.length; i++) n[i] = ALL[i][0];
        return n;
    }

    /** The likeliest site for this phone's region. */
    static int guess() {
        String c = Locale.getDefault().getCountry().toLowerCase(Locale.ROOT);
        String want = c.equals("gb") ? "co.uk" : c.equals("jp") ? "co.jp" : c.equals("au") || c.equals("br") || c.equals("mx") ? "com." + c : c;
        for (int i = 0; i < ALL.length; i++) if (ALL[i][0].equals("amazon." + want)) return i;
        return 0;
    }

    static String notebook(int site) {
        return Config.FAKE_AMAZON.isEmpty() ? "https://" + ALL[site][1] + "." + ALL[site][0] + "/notebook" : Config.FAKE_AMAZON + "/notebook";
    }

    static String signOut(int site) {
        String base = Config.FAKE_AMAZON.isEmpty() ? "https://www." + ALL[site][0] : Config.FAKE_AMAZON;
        return base + "/gp/flex/sign-out.html?action=sign-out";
    }

    static boolean isNotebook(int site, String url) {
        Uri a = Uri.parse(url), b = Uri.parse(notebook(site));
        return b.getAuthority().equals(a.getAuthority()) && a.getPath() != null && a.getPath().startsWith("/notebook");
    }

    static boolean isSignIn(String url) {
        String p = Uri.parse(url).getPath();
        return p != null && (p.startsWith("/ap/") || p.startsWith("/ax/"));
    }

    static boolean allowed(Uri u) {
        if (!Config.FAKE_AMAZON.isEmpty() && u.toString().startsWith(Config.FAKE_AMAZON + "/")) return true;
        String h = u.getHost();
        if (!"https".equals(u.getScheme()) || h == null) return false;
        for (String[] s : ALL) if (h.equals(s[0]) || h.endsWith("." + s[0])) return true;
        return false;
    }
}
