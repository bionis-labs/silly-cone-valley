package com.wails.app;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

final class WailsRoutes {
    private static final String RUNTIME = "/wails/runtime";
    private static final int MAX_DECODES = 4;

    private WailsRoutes() {
    }

    static boolean refuses(String path, boolean engineShown) {
        if (path == null) {
            return false;
        }
        String decoded = decoded(path);
        int cut = firstQueryOrFragment(decoded);
        String route = canonical(cut < 0 ? decoded : decoded.substring(0, cut)).toLowerCase(Locale.ROOT);
        if (route.equals(RUNTIME)) {
            return true;
        }
        return engineShown && (underEngineRoutes(path) || underEngineRoutes(route));
    }

    private static boolean underEngineRoutes(String path) {
        return path.startsWith("/wails/") || path.startsWith("/__capture__/");
    }

    private static String decoded(String text) {
        String current = text;
        for (int round = 0; round < MAX_DECODES; round++) {
            String next = unescaped(current);
            if (next.equals(current)) {
                break;
            }
            current = next;
        }
        return current;
    }

    private static String unescaped(String text) {
        StringBuilder out = new StringBuilder(text.length());
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            if (c == '%' && i + 2 < text.length()) {
                int high = Character.digit(text.charAt(i + 1), 16);
                int low = Character.digit(text.charAt(i + 2), 16);
                if (high >= 0 && low >= 0 && high < 8) {
                    out.append((char) (high * 16 + low));
                    i += 2;
                    continue;
                }
            }
            out.append(c);
        }
        return out.toString();
    }

    private static int firstQueryOrFragment(String text) {
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            if (c == '?' || c == '#') {
                return i;
            }
        }
        return -1;
    }

    private static String canonical(String path) {
        List<String> kept = new ArrayList<>();
        for (String part : path.replace('\\', '/').split("/")) {
            if (part.isEmpty() || part.equals(".")) {
                continue;
            }
            if (part.equals("..")) {
                if (!kept.isEmpty()) {
                    kept.remove(kept.size() - 1);
                }
                continue;
            }
            kept.add(part);
        }
        StringBuilder out = new StringBuilder("/");
        for (int i = 0; i < kept.size(); i++) {
            if (i > 0) {
                out.append('/');
            }
            out.append(kept.get(i));
        }
        return out.toString();
    }
}
