package io.github.gearboxgit.chainreaction;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.Context;
import android.content.Intent;
import android.os.Handler;
import android.os.Looper;
import android.text.InputFilter;
import android.text.InputType;
import android.util.Log;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.widget.EditText;
import android.widget.FrameLayout;

import java.net.InterfaceAddress;
import java.net.NetworkInterface;
import java.net.SocketException;
import java.util.Collections;

import io.github.gearboxgit.chainreaction.bridge.Bridge;
import io.github.gearboxgit.chainreaction.bridge.Device;

/**
 * What the game asks of Android. It calls from its own thread, so everything
 * that touches the screen is passed on to the main thread.
 */
class GameDevice implements Device {
    private static final String TAG = "ChainReaction";

    private final Context context;
    private final ClipboardManager clipboard;
    private final Handler main = new Handler(Looper.getMainLooper());

    // Used on the main thread only.
    private Activity activity;
    private AlertDialog editor;
    private boolean online;

    GameDevice(Context context) {
        this.context = context;
        clipboard = (ClipboardManager) context.getSystemService(Context.CLIPBOARD_SERVICE);
    }

    void attach(Activity a) {
        activity = a;
        keepAwake();
    }

    void detach(Activity a) {
        if (activity == a) {
            closeEditor();
            activity = null;
        }
    }

    @Override
    public void editText(String label, String value, long limit) {
        main.post(() -> openEditor(label, value, (int) limit));
    }

    @Override
    public void stopEditing() {
        main.post(this::closeEditor);
    }

    private void openEditor(String label, String value, int limit) {
        closeEditor();
        if (activity == null || activity.isFinishing()) {
            return;
        }
        EditText text = new EditText(activity);
        text.setSingleLine();
        // Names and codes are no words, so corrections would only do harm.
        text.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        // Without the second flag a landscape keyboard may cover the whole screen.
        text.setImeOptions(EditorInfo.IME_ACTION_DONE | EditorInfo.IME_FLAG_NO_EXTRACT_UI);
        text.setFilters(new InputFilter[] {new InputFilter.LengthFilter(limit)});
        text.setText(value);
        text.selectAll();

        FrameLayout frame = new FrameLayout(activity);
        int side = Math.round(20 * activity.getResources().getDisplayMetrics().density);
        frame.setPadding(side, side / 2, side, 0);
        frame.addView(text);

        AlertDialog dialog = new AlertDialog.Builder(activity)
                .setTitle(label)
                .setView(frame)
                .setPositiveButton(android.R.string.ok, (d, which) -> Bridge.edited(text.getText().toString()))
                .setNegativeButton(android.R.string.cancel, null)
                .create();
        text.setOnEditorActionListener((v, action, event) -> {
            Bridge.edited(text.getText().toString());
            dialog.dismiss();
            return true;
        });
        dialog.getWindow().setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_VISIBLE);
        dialog.show();
        text.requestFocus();
        editor = dialog;
    }

    private void closeEditor() {
        if (editor != null) {
            editor.dismiss();
            editor = null;
        }
    }

    @Override
    public String readClipboard() {
        ClipData clip = clipboard.getPrimaryClip();
        if (clip == null || clip.getItemCount() == 0) {
            return "";
        }
        CharSequence text = clip.getItemAt(0).coerceToText(context);
        return text == null ? "" : text.toString();
    }

    @Override
    public boolean writeClipboard(String text) {
        clipboard.setPrimaryClip(ClipData.newPlainText("Chain Reaction", text));
        return true;
    }

    @Override
    public void share(String text) {
        main.post(() -> {
            if (activity != null) {
                Intent send = new Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text);
                activity.startActivity(Intent.createChooser(send, null));
            }
        });
    }

    @Override
    public void setOnline(boolean on) {
        main.post(() -> {
            online = on;
            keepAwake();
            Intent service = new Intent(context, OnlineService.class);
            if (!on) {
                context.stopService(service);
                return;
            }
            try {
                context.startService(service);
            } catch (IllegalStateException e) {
                // The app has just left the screen. The match goes on, but
                // Android may pause it until the player returns.
                Log.w(TAG, "cannot stay online in the background", e);
            }
        });
    }

    /** Leaves the screen on while an opponent elsewhere may be about to move. */
    private void keepAwake() {
        if (activity == null) {
            return;
        }
        if (online) {
            activity.getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        } else {
            activity.getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        }
    }

    @Override
    public void leave() {
        main.post(() -> {
            if (activity != null) {
                activity.moveTaskToBack(true);
            }
        });
    }

    @Override
    public String addresses() {
        StringBuilder out = new StringBuilder();
        try {
            for (NetworkInterface i : Collections.list(NetworkInterface.getNetworkInterfaces())) {
                if (!i.isUp()) {
                    continue;
                }
                for (InterfaceAddress a : i.getInterfaceAddresses()) {
                    out.append(a.getAddress().getHostAddress()).append(' ');
                }
            }
        } catch (SocketException | NullPointerException e) { // the latter before Android 7, when offline
            Log.w(TAG, "cannot list the network addresses", e);
        }
        return out.toString();
    }
}
