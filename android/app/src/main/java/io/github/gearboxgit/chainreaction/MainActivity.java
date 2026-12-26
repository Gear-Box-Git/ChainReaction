package io.github.gearboxgit.chainreaction;

import android.app.Activity;
import android.os.Build;
import android.os.Bundle;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;

import io.github.gearboxgit.chainreaction.bridge.Bridge;
import io.github.gearboxgit.chainreaction.bridge.EbitenView;

/** Shows the game on the whole screen. */
public class MainActivity extends Activity {
    /** The game lives as long as the process and may outlive an activity. */
    private static GameDevice device;

    private static final int NONE = -1;

    private EbitenView view;
    private int finger = NONE; // the one that is followed

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        if (device == null) {
            device = new GameDevice(getApplicationContext());
            Bridge.start(device, getFilesDir().getPath());
        }
        device.attach(this);
        view = new EbitenView(this);
        setContentView(view);
    }

    // The game keeps running while it is visible but not in front, for example
    // beside a chat program in split screen.
    @Override
    protected void onStart() {
        super.onStart();
        view.resumeGame();
        Bridge.resume();
    }

    @Override
    protected void onStop() {
        Bridge.suspend();
        view.suspendGame();
        super.onStop();
    }

    @Override
    protected void onDestroy() {
        device.detach(this);
        super.onDestroy();
    }

    @Override
    public void onWindowFocusChanged(boolean focused) {
        super.onWindowFocusChanged(focused);
        if (focused) {
            hideBars(); // they come back with every dialog and keyboard
        }
    }

    @SuppressWarnings("deprecation") // the only way before Android 11
    private void hideBars() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            getWindow().setDecorFitsSystemWindows(false);
            WindowInsetsController bars = getWindow().getInsetsController();
            if (bars != null) {
                bars.setSystemBarsBehavior(WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE);
                bars.hide(WindowInsets.Type.systemBars());
            }
            return;
        }
        getWindow().getDecorView().setSystemUiVisibility(
                View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY
                        | View.SYSTEM_UI_FLAG_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
                        | View.SYSTEM_UI_FLAG_LAYOUT_STABLE
                        | View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN
                        | View.SYSTEM_UI_FLAG_LAYOUT_HIDE_NAVIGATION);
    }

    /**
     * Follows one finger. The game takes touches from here rather than from
     * EbitenView, which misses quick ones and does not tell of cancelled ones.
     */
    @Override
    public boolean dispatchTouchEvent(MotionEvent event) {
        int index = event.getActionIndex();
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN:
                finger = event.getPointerId(index);
                Bridge.touch(Bridge.TouchDown, event.getX(index), event.getY(index));
                break;
            case MotionEvent.ACTION_MOVE:
                int at = event.findPointerIndex(finger);
                if (at >= 0) {
                    Bridge.touch(Bridge.TouchMove, event.getX(at), event.getY(at));
                }
                break;
            case MotionEvent.ACTION_UP:
            case MotionEvent.ACTION_POINTER_UP:
                if (event.getPointerId(index) == finger) {
                    finger = NONE;
                    Bridge.touch(Bridge.TouchUp, event.getX(index), event.getY(index));
                }
                break;
            case MotionEvent.ACTION_CANCEL:
                finger = NONE;
                Bridge.touch(Bridge.TouchCancel, 0, 0);
                break;
        }
        return true;
    }

    /** EbitenView swallows every key, the volume buttons included. */
    @Override
    public boolean dispatchKeyEvent(KeyEvent event) {
        if (event.getKeyCode() == KeyEvent.KEYCODE_BACK) {
            if (event.getAction() == KeyEvent.ACTION_UP && !event.isCanceled()) {
                Bridge.back();
            }
            return true;
        }
        if (event.isSystem()) {
            return false;
        }
        return super.dispatchKeyEvent(event);
    }
}
