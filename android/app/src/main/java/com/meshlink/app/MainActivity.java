package com.meshlink.app;

import android.Manifest;
import android.app.Activity;
import android.app.AlertDialog;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.SharedPreferences;
import android.content.pm.PackageManager;
import android.graphics.Typeface;
import android.net.VpnService;
import android.os.Build;
import android.os.Bundle;
import android.os.Handler;
import android.os.Looper;
import android.view.Gravity;
import android.view.LayoutInflater;
import android.view.View;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;

import org.json.JSONArray;
import org.json.JSONObject;

import java.util.Locale;

import mobile.Mobile;

public class MainActivity extends Activity {
    private static final int REQUEST_VPN = 1;
    private static final int REQUEST_NOTIFY = 2;
    private static final String PREFS = "meshlink";

    private EditText nameInput;
    private Button toggleButton;
    private TextView statusText;
    private TextView stateText;
    private TextView vipText;
    private TextView trafficText;
    private View stateDot;
    private LinearLayout peerContainer;
    private TextView peerEmpty;
    private SharedPreferences prefs;

    private boolean connected;
    private final Handler handler = new Handler(Looper.getMainLooper());

    private final Runnable tick = new Runnable() {
        @Override
        public void run() {
            refreshStatus();
            handler.postDelayed(this, 1500);
        }
    };

    private final BroadcastReceiver statusReceiver = new BroadcastReceiver() {
        @Override
        public void onReceive(Context context, Intent intent) {
            String status = intent.getStringExtra(MeshlinkVpnService.EXTRA_STATUS);
            if (status != null) {
                statusText.setText(status);
            }
            if (MeshlinkVpnService.ACTION_STOPPED.equals(intent.getAction())) {
                setConnected(false);
            }
        }
    };

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        setContentView(R.layout.activity_main);
        if (Build.VERSION.SDK_INT >= 21) {
            getWindow().setStatusBarColor(0xFF1D4ED8);
        }
        prefs = getSharedPreferences(PREFS, MODE_PRIVATE);

        nameInput = findViewById(R.id.node_name);
        toggleButton = findViewById(R.id.toggle);
        statusText = findViewById(R.id.status);
        stateText = findViewById(R.id.state_text);
        vipText = findViewById(R.id.vip_text);
        trafficText = findViewById(R.id.traffic_text);
        stateDot = findViewById(R.id.state_dot);
        peerContainer = findViewById(R.id.peer_container);
        peerEmpty = findViewById(R.id.peer_empty);

        nameInput.setText(prefs.getString("name", ""));

        toggleButton.setOnClickListener(v -> {
            if (connected) {
                stopVpn();
            } else {
                startVpn();
            }
        });
        findViewById(R.id.settings).setOnClickListener(v -> showSettings());

        if (Build.VERSION.SDK_INT >= 33
                && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, REQUEST_NOTIFY);
        }
    }

    private void showSettings() {
        View view = LayoutInflater.from(this).inflate(R.layout.dialog_settings, null, false);
        EditText server = view.findViewById(R.id.server);
        EditText network = view.findViewById(R.id.network);
        EditText secret = view.findViewById(R.id.secret);
        EditText advertise = view.findViewById(R.id.advertise);
        CheckBox relay = view.findViewById(R.id.relay);

        server.setText(prefs.getString("server", ""));
        network.setText(prefs.getString("network", ""));
        secret.setText(prefs.getString("secret", ""));
        advertise.setText(prefs.getString("advertise", ""));
        relay.setChecked(prefs.getBoolean("relay", false));

        new AlertDialog.Builder(this)
                .setTitle("设置")
                .setView(view)
                .setPositiveButton("保存", (dialog, which) -> prefs.edit()
                        .putString("server", server.getText().toString().trim())
                        .putString("network", network.getText().toString().trim())
                        .putString("secret", secret.getText().toString().trim())
                        .putString("advertise", advertise.getText().toString().trim())
                        .putBoolean("relay", relay.isChecked())
                        .apply())
                .setNegativeButton("取消", null)
                .show();
    }

    @Override
    protected void onStart() {
        super.onStart();
        IntentFilter filter = new IntentFilter();
        filter.addAction(MeshlinkVpnService.ACTION_STATUS);
        filter.addAction(MeshlinkVpnService.ACTION_STOPPED);
        if (Build.VERSION.SDK_INT >= 33) {
            registerReceiver(statusReceiver, filter, Context.RECEIVER_NOT_EXPORTED);
        } else {
            registerReceiver(statusReceiver, filter);
        }
        handler.post(tick);
    }

    @Override
    protected void onStop() {
        super.onStop();
        unregisterReceiver(statusReceiver);
        handler.removeCallbacks(tick);
        prefs.edit().putString("name", nameInput.getText().toString().trim()).apply();
    }

    private void startVpn() {
        String name = nameInput.getText().toString().trim();
        if (name.isEmpty()) {
            statusText.setText("请填写节点名");
            return;
        }
        prefs.edit().putString("name", name).apply();
        String servers = prefs.getString("server", "");
        if (servers.isEmpty()) {
            statusText.setText("未配置服务器地址，可在左下角「设置」中填写；连接后将无法上线");
        }
        Intent prepare = VpnService.prepare(this);
        if (prepare != null) {
            startActivityForResult(prepare, REQUEST_VPN);
        } else {
            launchService();
        }
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode == REQUEST_VPN) {
            if (resultCode == RESULT_OK) {
                launchService();
            } else {
                statusText.setText("未授权 VPN 权限");
            }
        }
    }

    private void launchService() {
        Intent intent = new Intent(this, MeshlinkVpnService.class)
                .setAction(MeshlinkVpnService.ACTION_START)
                .putExtra(MeshlinkVpnService.EXTRA_SERVERS, prefs.getString("server", ""))
                .putExtra(MeshlinkVpnService.EXTRA_NAME, nameInput.getText().toString().trim())
                .putExtra(MeshlinkVpnService.EXTRA_RELAY, prefs.getBoolean("relay", false))
                .putExtra(MeshlinkVpnService.EXTRA_NETWORK, prefs.getString("network", ""))
                .putExtra(MeshlinkVpnService.EXTRA_SECRET, prefs.getString("secret", ""))
                .putExtra(MeshlinkVpnService.EXTRA_ADVERTISE, prefs.getString("advertise", ""));
        if (Build.VERSION.SDK_INT >= 26) {
            startForegroundService(intent);
        } else {
            startService(intent);
        }
        setConnected(true);
        statusText.setText("正在连接…");
    }

    private void stopVpn() {
        Intent intent = new Intent(this, MeshlinkVpnService.class)
                .setAction(MeshlinkVpnService.ACTION_STOP);
        startService(intent);
        setConnected(false);
        statusText.setText("已断开");
    }

    private void setConnected(boolean value) {
        connected = value;
        toggleButton.setText(value ? "断开" : "连接");
        nameInput.setEnabled(!value);
        findViewById(R.id.settings).setEnabled(!value);
    }

    private void refreshStatus() {
        try {
            JSONObject root = new JSONObject(Mobile.status());
            JSONObject self = root.optJSONObject("self");
            if (self == null || self.optString("vip").isEmpty()) {
                if (!connected) {
                    stateText.setText("未连接");
                    vipText.setText("");
                    trafficText.setText("上行 0 B   下行 0 B");
                    stateDot.setBackgroundResource(R.drawable.dot_idle);
                    renderPeers(new JSONArray());
                }
                return;
            }
            stateText.setText("已连接");
            stateDot.setBackgroundResource(R.drawable.dot_online);
            vipText.setText(self.optString("vip"));
            long up = self.optLong("bytes_up");
            long down = self.optLong("bytes_down");
            trafficText.setText(String.format(Locale.getDefault(),
                    "上行 %s   下行 %s   在线 %d 秒",
                    human(up), human(down), self.optLong("uptime_seconds")));
            renderPeers(root.optJSONArray("peers"));
        } catch (Exception ignored) {
        }
    }

    private void renderPeers(JSONArray peers) {
        peerContainer.removeAllViews();
        boolean empty = peers == null || peers.length() == 0;
        peerEmpty.setVisibility(empty ? View.VISIBLE : View.GONE);
        if (empty) {
            return;
        }
        for (int i = 0; i < peers.length(); i++) {
            JSONObject p = peers.optJSONObject(i);
            if (p == null) {
                continue;
            }
            LinearLayout row = new LinearLayout(this);
            row.setOrientation(LinearLayout.VERTICAL);
            row.setPadding(0, 10, 0, 10);

            LinearLayout top = new LinearLayout(this);
            top.setOrientation(LinearLayout.HORIZONTAL);
            top.setGravity(Gravity.CENTER_VERTICAL);

            TextView name = new TextView(this);
            name.setText(p.optString("name"));
            name.setTextColor(getColor(R.color.text));
            name.setTextSize(14);
            name.setTypeface(Typeface.DEFAULT_BOLD);
            LinearLayout.LayoutParams nameParams = new LinearLayout.LayoutParams(0,
                    LinearLayout.LayoutParams.WRAP_CONTENT, 1f);
            top.addView(name, nameParams);

            TextView path = new TextView(this);
            String pathText = p.optString("path");
            path.setText(pathLabel(pathText));
            path.setTextColor(getColor(pathText.startsWith("direct") || pathText.startsWith("relay")
                    ? R.color.success : R.color.warning));
            path.setTextSize(12);
            top.addView(path);

            row.addView(top);

            TextView detail = new TextView(this);
            String vip = p.optString("vip");
            long rtt = p.optLong("rtt_ms");
            detail.setText(vip + (rtt > 0 ? String.format(Locale.getDefault(), " · %d ms", rtt) : ""));
            detail.setTextColor(getColor(R.color.muted));
            detail.setTextSize(12);
            detail.setPadding(0, 4, 0, 0);
            row.addView(detail);

            peerContainer.addView(row);

            View divider = new View(this);
            divider.setBackgroundColor(getColor(R.color.divider));
            LinearLayout.LayoutParams dp = new LinearLayout.LayoutParams(
                    LinearLayout.LayoutParams.MATCH_PARENT, 1);
            peerContainer.addView(divider, dp);
        }
    }

    private String pathLabel(String path) {
        if (path == null || path.isEmpty()) {
            return "服务器";
        }
        if (path.startsWith("direct")) {
            return "直连";
        }
        if (path.startsWith("relay:")) {
            return "中继 " + path.substring(6);
        }
        return "服务器";
    }

    private String human(long bytes) {
        String[] units = {"B", "KB", "MB", "GB"};
        double value = bytes;
        int i = 0;
        while (value >= 1024 && i < units.length - 1) {
            value /= 1024;
            i++;
        }
        return String.format(Locale.getDefault(), i == 0 ? "%.0f %s" : "%.1f %s", value, units[i]);
    }
}
