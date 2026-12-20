// Copyright 2023 Cogent Core. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// Based on https://github.com/golang/mobile
// Copyright 2014 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

// VERY IMPORTANT: after making any changes to this file, you need
// to run go generate in github.com/cogentcore/core/mobile and reinstall
// the core tool.

package org.golang.app;

import android.app.Activity;
import android.app.NativeActivity;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ActivityInfo;
import android.content.pm.PackageManager;
import android.content.res.Configuration;
import android.graphics.Rect;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.text.Editable;
import android.text.InputType;
import android.text.TextWatcher;
import android.util.Log;
import android.view.Gravity;
import android.view.KeyCharacterMap;
import android.view.View;
import android.view.WindowInsets;
import android.view.WindowInsetsController;
import android.view.inputmethod.BaseInputConnection;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;
import android.view.inputmethod.InputConnectionWrapper;
import android.view.inputmethod.InputMethodManager;
import android.view.KeyEvent;
import android.view.GestureDetector;
import android.view.ScaleGestureDetector;
import android.view.MotionEvent;
import android.widget.EditText;
import java.util.concurrent.atomic.AtomicLong;
import android.widget.FrameLayout;
import android.widget.TextView;
import android.widget.TextView.OnEditorActionListener;

public class GoNativeActivity extends NativeActivity {
	private static GoNativeActivity goNativeActivity;

	private static final int DEFAULT_INPUT_TYPE = InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS;

	private native void insetsChanged(int top, int bottom, int left, int right);

	private native void keyboardTyped(String str);

	private native void keyboardDelete();

	private native void compositionChanged(String str, int start, int end);

	private native void setDarkMode(boolean dark);

	private native void setLocaleFormats(String date, String time);

	private native void scaled(float scaleFactor, float posX, float posY);

	// notifyPermission sends whether notifications are allowed to Go,
	// after notifyRequestPermission.
	private native void notifyPermission(boolean allowed);

	// notifyClicked sends the ID of a clicked notification to Go.
	private native void notifyClicked(String id);

	// the request code of the request for the notification permission
	private static final int NOTIFY_PERMISSION_REQUEST = 7001;

	private EditText mTextEdit;
	private boolean ignoreKey = false;

	// committed is the text of mTextEdit outside of the composing span of the
	// input method, as last sent, and composition is the composing text.
	private String committed = " ";
	private String composition = "";

	// textChangePending is whether textChanged has been posted.
	private boolean textChangePending = false;

	// keyboardSent counts the changes of the text that the keyboard has
	// sent as key events, after sending them (see setTextBefore).
	private static final AtomicLong keyboardSent = new AtomicLong();

	// textBefore is the text that mTextEdit was last set to by
	// setTextBefore, which doShowKeyboard starts with, as it can run after
	// it, or null if it has not been set.
	private String textBefore = null;

	public GoNativeActivity() {
		super();
		goNativeActivity = this;
	}

	// context returns the context of the app, for notifications.
	static Context context() {
		return goNativeActivity.getApplicationContext();
	}

	// notifyShow shows the given notification now (called from Go).
	static void notifyShow(String id, String title, String body) {
		Notify.show(id, title, body);
	}

	// notifySync schedules the given notifications (called from Go).
	static void notifySync(String[] ids, String[] titles, String[] bodies, long[] times) {
		Notify.sync(ids, titles, bodies, times);
	}

	// notifyRequestPermission asks for permission to show notifications on
	// Android 13 and later, if they are not allowed yet, sending the answer
	// to Go with notifyPermission (called from Go).
	static void notifyRequestPermission() {
		goNativeActivity.runOnUiThread(new Runnable() {
			@Override
			public void run() {
				GoNativeActivity a = goNativeActivity;
				if (Notify.allowed(a) || Build.VERSION.SDK_INT < 33) {
					a.notifyPermission(Notify.allowed(a));
					return;
				}
				a.requestPermissions(new String[] { "android.permission.POST_NOTIFICATIONS" }, NOTIFY_PERMISSION_REQUEST);
			}
		});
	}

	@Override
	public void onRequestPermissionsResult(int requestCode, String[] permissions, int[] results) {
		super.onRequestPermissionsResult(requestCode, permissions, results);
		if (requestCode == NOTIFY_PERMISSION_REQUEST) {
			notifyPermission(results.length > 0 && results[0] == PackageManager.PERMISSION_GRANTED);
		}
	}

	// deliverNotifyClick sends the ID of the clicked notification of the
	// given intent to Go, if it is from a notification (see Notify.post).
	private void deliverNotifyClick(Intent in) {
		if (in == null) {
			return;
		}
		String id = in.getStringExtra(Notify.EXTRA_ID);
		if (id != null) {
			in.removeExtra(Notify.EXTRA_ID); // only once
			notifyClicked(id);
		}
	}

	@Override
	protected void onNewIntent(Intent in) {
		super.onNewIntent(in);
		setIntent(in);
		deliverNotifyClick(in);
	}

	String getTmpdir() {
		return getCacheDir().getAbsolutePath();
	}

	void updateLayout() {
		try {
			WindowInsets insets = getWindow().getDecorView().getRootWindowInsets();
			if (insets == null) {
				return;
			}

			insetsChanged(insets.getSystemWindowInsetTop(), insets.getSystemWindowInsetBottom(),
					insets.getSystemWindowInsetLeft(), insets.getSystemWindowInsetRight());
		} catch (java.lang.NoSuchMethodError e) {
			Rect insets = new Rect();
			getWindow().getDecorView().getWindowVisibleDisplayFrame(insets);

			View view = findViewById(android.R.id.content).getRootView();
			insetsChanged(insets.top, view.getHeight() - insets.height() - insets.top,
					insets.left, view.getWidth() - insets.width() - insets.left);
		}
	}

	static void showKeyboard(int keyboardType) {
		goNativeActivity.doShowKeyboard(keyboardType);
	}

	void doShowKeyboard(final int keyboardType) {
		runOnUiThread(new Runnable() {
			@Override
			public void run() {
				int imeOptions = EditorInfo.IME_ACTION_DONE;
				int inputType = DEFAULT_INPUT_TYPE;
				switch (keyboardType) {
					case 1:
						break;
					case 2:
						imeOptions = EditorInfo.IME_FLAG_NO_ENTER_ACTION;
						break;
					case 3:
						inputType |= InputType.TYPE_CLASS_NUMBER | InputType.TYPE_NUMBER_VARIATION_NORMAL;
						break;
					case 4:
						inputType |= InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_VISIBLE_PASSWORD;
						break;
					case 5:
						inputType |= InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_EMAIL_ADDRESS;
						break;
					case 6:
						inputType |= InputType.TYPE_CLASS_PHONE;
						break;
					case 7:
						inputType |= InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI;
						break;
					default:
						Log.e("Go", "unknown keyboard type, use default");
				}
				mTextEdit.setImeOptions(imeOptions);
				mTextEdit.setInputType(inputType);

				mTextEdit.setOnEditorActionListener(new OnEditorActionListener() {
					@Override
					public boolean onEditorAction(TextView v, int actionId, KeyEvent event) {
						if (actionId == EditorInfo.IME_ACTION_DONE) {
							keyboardTyped("\n");
							keyboardSent.incrementAndGet();
						}
						return false;
					}
				});

				// always place one character so all keyboards can send backspace
				resetText();
				if (textBefore != null) { // the text before the cursor, if already set
					setEditText(textBefore);
				}

				mTextEdit.setVisibility(View.VISIBLE);
				mTextEdit.bringToFront();
				mTextEdit.requestFocus();

				InputMethodManager m = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
				m.showSoftInput(mTextEdit, 0);
			}
		});
	}

	static void hideKeyboard() {
		goNativeActivity.doHideKeyboard();
	}

	void doHideKeyboard() {
		InputMethodManager imm = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
		View view = findViewById(android.R.id.content).getRootView();
		imm.hideSoftInputFromWindow(view.getWindowToken(), 0);

		runOnUiThread(new Runnable() {
			@Override
			public void run() {
				mTextEdit.setVisibility(View.GONE);
			}
		});
	}

	// posted posts textChanged, returning the given result, for the input connection.
	boolean posted(boolean result) {
		postTextChanged();
		return result;
	}

	// postTextChanged posts a call to textChanged, after the current
	// edits of the input method, if one is not pending already.
	void postTextChanged() {
		if (textChangePending) {
			return;
		}
		textChangePending = true;
		mTextEdit.post(new Runnable() {
			@Override
			public void run() {
				textChangePending = false;
				Editable s = mTextEdit.getText();
				textChanged(s);
				// always place one character so all keyboards can send backspace
				if (s.length() < 1) {
					resetText();
				}
			}
		});
	}

	// keyboardSentCount returns the count of the changes of the text that the
	// keyboard has sent as key events (see setTextBefore).
	static long keyboardSentCount() {
		return keyboardSent.get();
	}

	// setTextBefore sets the text of mTextEdit to the given text before the
	// cursor in the focused text widget (after the placeholder space; see
	// resetText), as the context of the suggestions and corrections of the
	// keyboard, if it differs, as after the cursor moves or the text changes
	// other than by the keyboard. The keyboard otherwise replaces words of
	// the text it typed, not those around the cursor: accepting a suggestion
	// then garbled the text. It is only set if the keyboard has not changed
	// the text since the given count of the changes that it sent, which the
	// text before the cursor includes: it is otherwise out of date, and
	// setting it would undo the keys typed since then. The text before the
	// cursor is the end of a longer text if truncated is true: it is then the
	// same if the text of mTextEdit ends with it. It does nothing while text
	// is being composed.
	static void setTextBefore(String before, long sent, boolean truncated) {
		goNativeActivity.doSetTextBefore(before, sent, truncated);
	}

	void doSetTextBefore(final String before, final long sent, final boolean truncated) {
		runOnUiThread(new Runnable() {
			@Override
			public void run() {
				if (mTextEdit == null || keyboardSent.get() != sent || textChangePending) {
					return;
				}
				String text = " " + before;
				textBefore = text;
				Editable s = mTextEdit.getText();
				if (!composition.isEmpty() || BaseInputConnection.getComposingSpanStart(s) >= 0) {
					return;
				}
				if (s.toString().equals(committed) && (committed.equals(text) || (truncated && committed.endsWith(before)))) {
					return;
				}
				setEditText(text);
				// the keyboard reads the text again, for its suggestions
				InputMethodManager m = (InputMethodManager) getSystemService(Context.INPUT_METHOD_SERVICE);
				m.restartInput(mTextEdit);
			}
		});
	}

	// setEditText sets the text of mTextEdit to the given committed text,
	// with the cursor at its end, without sending it as typed text.
	void setEditText(String text) {
		ignoreKey = true;
		mTextEdit.setText(text);
		mTextEdit.setSelection(text.length());
		ignoreKey = false;
		committed = text;
	}

	// resetText resets the text of mTextEdit to one placeholder character,
	// so that all keyboards can send backspace, ending any composition.
	// It is a space, as keyboards do not compose words after other
	// characters, such as digits.
	void resetText() {
		ignoreKey = true;
		mTextEdit.setText(" ");
		mTextEdit.setSelection(mTextEdit.getText().length());
		ignoreKey = false;
		committed = " ";
		if (!composition.isEmpty()) {
			composition = "";
			compositionChanged("", 0, 0);
		}
	}

	// textChanged sends the changes to the text of mTextEdit: the composing
	// text of the input method (such as a word being typed, or text being
	// converted to Chinese or Japanese characters), which is not yet
	// committed, as a composition, and the changes to the other text as typed
	// text and backspaces, at the cursor.
	void textChanged(Editable s) {
		String text = s.toString();
		String comp = "";
		String com = text;
		int cs = BaseInputConnection.getComposingSpanStart(s);
		int ce = BaseInputConnection.getComposingSpanEnd(s);
		if (cs >= 0 && ce > cs && ce <= text.length()) {
			comp = text.substring(cs, ce);
			com = text.substring(0, cs) + text.substring(ce);
		}
		if (comp.isEmpty() && !composition.isEmpty()) { // ended before the committed text
			composition = "";
			compositionChanged("", 0, 0);
		}
		int n = Math.min(committed.length(), com.length());
		int pre = 0;
		while (pre < n && committed.charAt(pre) == com.charAt(pre)) {
			pre++;
		}
		int suf = 0;
		while (suf < n - pre && committed.charAt(committed.length() - 1 - suf) == com.charAt(com.length() - 1 - suf)) {
			suf++;
		}
		String deleted = committed.substring(pre, committed.length() - suf);
		for (int i = 0; i < deleted.codePointCount(0, deleted.length()); i++) {
			keyboardDelete();
		}
		String inserted = com.substring(pre, com.length() - suf);
		if (!inserted.isEmpty()) {
			keyboardTyped(inserted);
		}
		if (!deleted.isEmpty() || !inserted.isEmpty()) {
			keyboardSent.incrementAndGet();
		}
		committed = com;
		if (!comp.isEmpty() && !comp.equals(composition)) {
			composition = comp;
			int cur = comp.codePointCount(0, comp.length());
			compositionChanged(comp, cur, cur);
		}
	}

	static int getRune(int deviceId, int keyCode, int metaState) {
		try {
			int rune = KeyCharacterMap.load(deviceId).get(keyCode, metaState);
			if (rune == 0) {
				return -1;
			}
			return rune;
		} catch (KeyCharacterMap.UnavailableException e) {
			return -1;
		} catch (Exception e) {
			Log.e("Go", "exception reading KeyCharacterMap", e);
			return -1;
		}
	}

	private void load() {
		// Interestingly, NativeActivity uses a different method
		// to find native code to execute, avoiding
		// System.loadLibrary. The result is Java methods
		// implemented in C with JNIEXPORT (and JNI_OnLoad) are not
		// available unless an explicit call to System.loadLibrary
		// is done. So we do it here, borrowing the name of the
		// library from the same AndroidManifest.xml metadata used
		// by NativeActivity.
		try {
			ActivityInfo ai = getPackageManager().getActivityInfo(
					getIntent().getComponent(), PackageManager.GET_META_DATA);
			if (ai.metaData == null) {
				Log.e("Go", "loadLibrary: no manifest metadata found");
				return;
			}
			String libName = ai.metaData.getString("android.app.lib_name");
			System.loadLibrary(libName);
		} catch (Exception e) {
			Log.e("Go", "loadLibrary failed", e);
		}
	}

	@Override
	public void onCreate(Bundle savedInstanceState) {
		load();
		// the theme of the system is set before the native activity starts
		// the app, so that it starts with it, and the system bars after it,
		// when the window has its views
		boolean dark = isDark(getResources().getConfiguration());
		setDarkMode(dark);
		updateLocaleFormats();
		super.onCreate(savedInstanceState);
		setupEntry();
		updateSystemBars(dark);

		View view = findViewById(android.R.id.content).getRootView();
		view.addOnLayoutChangeListener(new View.OnLayoutChangeListener() {
			public void onLayoutChange(View v, int left, int top, int right, int bottom,
					int oldLeft, int oldTop, int oldRight, int oldBottom) {
				GoNativeActivity.this.updateLayout();
			}
		});

		mScaleDetector = new ScaleGestureDetector(this, new ScaleGestureListener());
		if (savedInstanceState == null) { // not for a recreated activity
			deliverNotifyClick(getIntent());
		}
	}

	private void setupEntry() {
		runOnUiThread(new Runnable() {
			@Override
			public void run() {
				// The input connection of the input method is wrapped to get the
				// text and its composing span after each of its edits, as the
				// span is set after the text changes, and can change by itself.
				mTextEdit = new EditText(goNativeActivity) {
					@Override
					public InputConnection onCreateInputConnection(EditorInfo outAttrs) {
						InputConnection ic = super.onCreateInputConnection(outAttrs);
						if (ic == null) {
							return null;
						}
						return new InputConnectionWrapper(ic, false) {
							@Override
							public boolean setComposingText(CharSequence text, int newCursorPosition) {
								return posted(super.setComposingText(text, newCursorPosition));
							}

							@Override
							public boolean setComposingRegion(int start, int end) {
								return posted(super.setComposingRegion(start, end));
							}

							@Override
							public boolean finishComposingText() {
								return posted(super.finishComposingText());
							}

							@Override
							public boolean commitText(CharSequence text, int newCursorPosition) {
								return posted(super.commitText(text, newCursorPosition));
							}

							@Override
							public boolean deleteSurroundingText(int beforeLength, int afterLength) {
								return posted(super.deleteSurroundingText(beforeLength, afterLength));
							}

							@Override
							public boolean endBatchEdit() {
								return posted(super.endBatchEdit());
							}
						};
					}
				};
				mTextEdit.setVisibility(View.GONE);
				mTextEdit.setInputType(DEFAULT_INPUT_TYPE);

				FrameLayout.LayoutParams mEditTextLayoutParams = new FrameLayout.LayoutParams(
						FrameLayout.LayoutParams.WRAP_CONTENT, FrameLayout.LayoutParams.WRAP_CONTENT);
				mTextEdit.setLayoutParams(mEditTextLayoutParams);
				addContentView(mTextEdit, mEditTextLayoutParams);

				// always place one character so all keyboards can send backspace
				mTextEdit.setText(" ");
				mTextEdit.setSelection(mTextEdit.getText().length());

				mTextEdit.addTextChangedListener(new TextWatcher() {
					@Override
					public void onTextChanged(CharSequence s, int start, int before, int count) {
					}

					@Override
					public void beforeTextChanged(CharSequence s, int start, int count, int after) {
					}

					@Override
					public void afterTextChanged(Editable s) {
						if (ignoreKey) {
							return;
						}
						postTextChanged();
					}
				});
			}
		});
	}

	@Override
	public void onConfigurationChanged(Configuration config) {
		super.onConfigurationChanged(config);
		updateTheme(config);
	}

	protected void updateTheme(Configuration config) {
		boolean dark = isDark(config);
		setDarkMode(dark);
		updateSystemBars(dark);
		updateLocaleFormats();
	}

	// updateLocaleFormats sends the patterns of the date and time formats
	// of the user to Go, which include the 24-hour clock setting.
	protected void updateLocaleFormats() {
		String date = "";
		String time = "";
		java.text.DateFormat df = android.text.format.DateFormat.getDateFormat(this);
		if (df instanceof java.text.SimpleDateFormat) {
			date = ((java.text.SimpleDateFormat) df).toPattern();
		}
		java.text.DateFormat tf = android.text.format.DateFormat.getTimeFormat(this);
		if (tf instanceof java.text.SimpleDateFormat) {
			time = ((java.text.SimpleDateFormat) tf).toPattern();
		}
		setLocaleFormats(date, time);
	}

	// isDark returns whether the given configuration is in dark mode.
	static boolean isDark(Configuration config) {
		return (config.uiMode & Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES;
	}

	// updateSystemBars makes the icons of the system bars (the status and
	// navigation bars) dark in light mode when the app is drawn behind them
	// (edge to edge), as Android 15 (API 35) does for apps that target it,
	// so that they show on the light background of the app, which fills
	// them, without the scrims that Android adds over them; otherwise the
	// bars have their own dark background, with light icons.
	void updateSystemBars(final boolean dark) {
		if (Build.VERSION.SDK_INT < 35 || getApplicationInfo().targetSdkVersion < 35) {
			return;
		}
		runOnUiThread(new Runnable() {
			@Override
			public void run() {
				WindowInsetsController c = getWindow().getInsetsController();
				if (c == null) {
					return;
				}
				int light = WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS
						| WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
				c.setSystemBarsAppearance(dark ? 0 : light, light);
				// no translucent scrims over the bars, as the icons contrast
				// with the background of the app, which fills them
				getWindow().setStatusBarContrastEnforced(false);
				getWindow().setNavigationBarContrastEnforced(false);
			}
		});
	}

	private ScaleGestureDetector mScaleDetector;

	@Override
	public boolean onTouchEvent(MotionEvent event) {
		this.mScaleDetector.onTouchEvent(event);
		return super.onTouchEvent(event);
	}

	class ScaleGestureListener extends ScaleGestureDetector.SimpleOnScaleGestureListener {
		@Override
		public boolean onScale(ScaleGestureDetector detector) {
			scaled(detector.getScaleFactor(), detector.getFocusX(), detector.getFocusY());
			return true;
		}
	}
}
