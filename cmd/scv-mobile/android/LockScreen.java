package com.wails.app;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.ColorFilter;
import android.graphics.Paint;
import android.graphics.PixelFormat;
import android.graphics.Typeface;
import android.graphics.drawable.Drawable;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;

final class LockScreen {
    private static final int[][] MARK = {
        {0xFFFF8A1F, 48, 56, 160, 16}, {0xFFFF8A1F, 48, 72, 160, 16},
        {0xFFFF8A1F, 64, 104, 128, 16}, {0xFFFF8A1F, 64, 120, 128, 16},
        {0xFFFF8A1F, 80, 136, 96, 16}, {0xFFFF8A1F, 80, 152, 96, 16},
        {0xFFFF8A1F, 96, 168, 64, 16}, {0xFFFF8A1F, 96, 184, 64, 16},
        {0xFFFF8A1F, 112, 200, 32, 16}, {0xFFFF8A1F, 112, 216, 32, 16},
        {0xFFFF9D43, 16, 24, 224, 16}, {0xFFFF9D43, 32, 40, 192, 16},
        {0, 64, 88, 128, 16},
    };
    private static final int BAND = 0;
    private static final int MARK_SIZE_DP = 96;
    private static final int BUTTON_WIDTH_DP = 240;
    private static final int BUTTON_HEIGHT_DP = 48;
    private static final int STEP_DP = 3;
    private static final int FACE_DP = 3;
    private static final int FILL = 0xFF1F6FC9;
    private static final int LOW = 0xFF004A93;

    private LockScreen() {
    }

    static View build(Context context, boolean night, String name, String unlock, View.OnClickListener onUnlock) {
        float dp = context.getResources().getDisplayMetrics().density;

        View mark = mark(context, night);
        TextView title = title(context, night, name, 24);

        PixelButton button = new PixelButton(context, dp);
        button.setText(unlock);
        button.setOnClickListener(onUnlock);

        LinearLayout content = new LinearLayout(context);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setGravity(Gravity.CENTER_HORIZONTAL);
        int markSize = Math.round(MARK_SIZE_DP * dp);
        content.addView(mark, new LinearLayout.LayoutParams(markSize, markSize));
        LinearLayout.LayoutParams titleParams = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        titleParams.topMargin = Math.round(20 * dp);
        content.addView(title, titleParams);
        LinearLayout.LayoutParams buttonParams = new LinearLayout.LayoutParams(Math.round(BUTTON_WIDTH_DP * dp), Math.round(BUTTON_HEIGHT_DP * dp));
        buttonParams.topMargin = Math.round(32 * dp);
        content.addView(button, buttonParams);

        LinearLayout top = new LinearLayout(context);
        top.setGravity(Gravity.CENTER);
        top.addView(content);

        LinearLayout screen = new LinearLayout(context);
        screen.setOrientation(LinearLayout.VERTICAL);
        screen.setBackgroundColor(night ? 0xFF060C14 : 0xFFF4F8FD);
        screen.setClickable(true);
        screen.setFocusable(true);
        screen.addView(top, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));
        screen.addView(new View(context), new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f));
        return screen;
    }

    static View connecting(Context context, boolean night, String text) {
        float dp = context.getResources().getDisplayMetrics().density;
        int markSize = Math.round(88 * dp);
        TextView title = title(context, night, text, 17);
        LinearLayout column = new LinearLayout(context);
        column.setOrientation(LinearLayout.VERTICAL);
        column.setGravity(Gravity.CENTER);
        column.setBackgroundColor(night ? 0xFF060C14 : 0xFFF4F8FD);
        column.setClickable(true);
        column.setFocusable(true);
        column.addView(mark(context, night), new LinearLayout.LayoutParams(markSize, markSize));
        LinearLayout.LayoutParams titleParams = new LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        titleParams.topMargin = Math.round(20 * dp);
        column.addView(title, titleParams);
        return column;
    }

    private static View mark(Context context, boolean night) {
        View mark = new View(context) {
            private final Paint paint = new Paint();

            @Override
            protected void onDraw(Canvas canvas) {
                float unit = getWidth() / 256f;
                for (int[] rect : MARK) {
                    paint.setColor(rect[0] == BAND ? (night ? Color.WHITE : 0xFFDBDBDB) : rect[0]);
                    canvas.drawRect(rect[1] * unit, rect[2] * unit, (rect[1] + rect[3]) * unit, (rect[2] + rect[4]) * unit, paint);
                }
            }
        };
        mark.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        return mark;
    }

    private static TextView title(Context context, boolean night, String text, int sp) {
        TextView title = new TextView(context);
        title.setText(text);
        title.setTextColor(night ? 0xFFE4F0FF : 0xFF0D1F35);
        title.setTextSize(TypedValue.COMPLEX_UNIT_SP, sp);
        title.setTypeface(Typeface.create("sans-serif", Typeface.BOLD));
        title.setLetterSpacing(-0.02f);
        title.setGravity(Gravity.CENTER);
        return title;
    }

    private static final class PixelButton extends Button {
        private final int face;
        private final PixelFace background;

        PixelButton(Context context, float dp) {
            super(context);
            face = Math.round(FACE_DP * dp);
            background = new PixelFace(Math.round(STEP_DP * dp), face);
            setBackground(background);
            setStateListAnimator(null);
            setAllCaps(false);
            setTextColor(Color.WHITE);
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 16);
            setTypeface(Typeface.create("sans-serif", Typeface.BOLD));
            setGravity(Gravity.CENTER);
            setPadding(0, 0, 0, face);
        }

        @Override
        public void setPressed(boolean pressed) {
            super.setPressed(pressed);
            background.pressed(pressed);
            setPadding(0, pressed ? face : 0, 0, pressed ? 0 : face);
        }
    }

    private static final class PixelFace extends Drawable {
        private final int step;
        private final int face;
        private final Paint paint = new Paint();
        private boolean pressed;

        PixelFace(int step, int face) {
            this.step = step;
            this.face = face;
        }

        void pressed(boolean value) {
            pressed = value;
            invalidateSelf();
        }

        @Override
        public void draw(Canvas canvas) {
            int w = getBounds().width();
            int h = getBounds().height();
            int top = pressed ? face : 0;
            int body = h - face;
            stack(canvas, face, w, body, LOW);
            stack(canvas, top, w, body, FILL);
        }

        private void stack(Canvas canvas, int top, int width, int height, int color) {
            paint.setColor(color);
            canvas.drawRect(step * 2, top, width - step * 2, top + height, paint);
            canvas.drawRect(step, top + step, width - step, top + height - step, paint);
            canvas.drawRect(0, top + step * 2, width, top + height - step * 2, paint);
        }

        @Override
        public void setAlpha(int alpha) {
        }

        @Override
        public void setColorFilter(ColorFilter filter) {
        }

        @Override
        public int getOpacity() {
            return PixelFormat.TRANSLUCENT;
        }
    }
}
