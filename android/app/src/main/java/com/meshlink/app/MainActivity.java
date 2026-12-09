package com.meshlink.app;

import android.Manifest;
import android.app.Activity;
import android.content.BroadcastReceiver;
import android.content.Context;
import android.content.Intent;
import android.content.IntentFilter;
import android.content.pm.PackageManager;
import android.net.VpnService;
import android.os.Build;
import android.os.Bundle;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.TextView;

public class MainActivity extends Activity {
    private static final int REQUEST_VPN = 1;
    private static final int REQUEST_NOTIFY = 2;

    private EditText serverInput;
    private EditText nameInput;
    private CheckBox relayInput;
    private EditText networkInput;
    private EditText secretInput;
    private EditText advertiseInput;
    private Button toggleButton;
    private TextView statusText;
    private boolean connected;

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

        serverInput = findViewById(R.id.server);
        nameInput = findViewById(R.id.node_name);
        relayInput = findViewById(R.id.relay);
        networkInput = findViewById(R.id.network);
        secretInput = findViewById(R.id.secret);
        advertiseInput = findViewById(R.id.advertise);
        toggleButton = findViewById(R.id.toggle);
        statusText = findViewById(R.id.status);

        toggleButton.setOnClickListener(v -> {
            if (connected) {
                stopVpn();
            } else {
                startVpn();
            }
        });

        if (Build.VERSION.SDK_INT >= 33
                && checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(new String[]{Manifest.permission.POST_NOTIFICATIONS}, REQUEST_NOTIFY);
        }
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
    }

    @Override
    protected void onStop() {
        super.onStop();
        unregisterReceiver(statusReceiver);
    }

    private void startVpn() {
        String servers = serverInput.getText().toString().trim();
        String name = nameInput.getText().toString().trim();
        if (servers.isEmpty() || name.isEmpty()) {
            statusText.setText("请填写服务器地址和节点名");
            return;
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
                .putExtra(MeshlinkVpnService.EXTRA_SERVERS, serverInput.getText().toString().trim())
                .putExtra(MeshlinkVpnService.EXTRA_NAME, nameInput.getText().toString().trim())
                .putExtra(MeshlinkVpnService.EXTRA_RELAY, relayInput.isChecked())
                .putExtra(MeshlinkVpnService.EXTRA_NETWORK, networkInput.getText().toString().trim())
                .putExtra(MeshlinkVpnService.EXTRA_SECRET, secretInput.getText().toString().trim())
                .putExtra(MeshlinkVpnService.EXTRA_ADVERTISE, advertiseInput.getText().toString().trim());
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
    }
}
