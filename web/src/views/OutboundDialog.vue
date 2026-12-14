<template>
  <a-modal :open="open" :title="title" :width="kind === 'static' ? '880px' : '720px'" :confirm-loading="busy" ok-text="Save" destroy-on-close
    @ok="save" @cancel="$emit('update:open', false)">
    <a-form ref="formRef" layout="vertical" :model="form">
      <a-tabs v-model:active-key="tab">
        <a-tab-pane key="general" force-render>
          <template #tab><ProfileOutlined /> General</template>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="ID" name="id" :rules="[{ pattern: idPattern, message: 'Letters, digits, space, _ . - (up to 48)' }]"
                :extra="outbound ? 'Unique among outbounds and fallbacks; references are updated on rename' : 'Unique, allocated automatically when empty'">
                <a-input v-model:value="form.id" :placeholder="outbound ? outbound.id : `${shortLabels[kind]} N`" />
              </a-form-item>
            </a-col>
            <a-col :span="4"><a-form-item label="Enabled"><a-switch v-model:checked="form.enabled" /></a-form-item></a-col>
            <a-col :span="4"><a-form-item label="Statistics" tooltip="Count traffic and draw it on the charts"><a-switch v-model:checked="form.statistics" /></a-form-item></a-col>
            <a-col :span="4">
              <a-form-item label="Verbose" :tooltip="verboseHint"><a-switch v-model:checked="form.verbose" /></a-form-item>
            </a-col>
            <a-col :span="24">
              <a-form-item :extra="autostartHint">
                <a-checkbox v-model:checked="form.autostart">Start automatically when the router starts</a-checkbox>
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="Connection attempts" name="attempts" :rules="range(1, 100)" :extra="attemptsHint">
                <a-input-number v-model:value="form.attempts" style="width: 100%" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="Reconnection timeout, seconds" name="reconnect_timeout" :rules="range(1, 3600)" extra="Pause between connection attempts">
                <a-input-number v-model:value="form.reconnect_timeout" style="width: 100%" />
              </a-form-item>
            </a-col>
          </a-row>
        </a-tab-pane>
        <a-tab-pane key="type" force-render>
          <template #tab><ControlOutlined /> {{ typeLabels[kind] }}</template>
          <template v-if="kind === 'host'">
            <a-form-item label="Outgoing connection">
              <a-radio-group v-model:value="form.host.mode">
                <a-radio value="default">Default host routing</a-radio>
                <a-radio value="interface">Specific network interface</a-radio>
              </a-radio-group>
            </a-form-item>
            <a-row :gutter="16" v-if="form.host.mode === 'interface'">
              <a-col :span="14">
                <a-form-item label="Interface" :name="['host', 'interface']" :rules="[{ required: true, message: 'Select interface' }]">
                  <a-select v-model:value="form.host.interface" show-search :options="interfaceOptions" placeholder="Select interface" />
                </a-form-item>
              </a-col>
              <a-col :span="10">
                <a-form-item label="Gateway (optional)" :name="['host', 'gateway']" :rules="[{ pattern: ipPattern, message: 'Enter IP address' }]"
                  extra="Needed when the interface has no default route">
                  <a-input v-model:value="form.host.gateway" placeholder="192.168.1.1" />
                </a-form-item>
              </a-col>
            </a-row>
          </template>
          <template v-else-if="kind === 'socks5'">
            <a-row :gutter="16">
              <a-col :span="16"><a-form-item label="Server" :name="['socks5', 'server']" :rules="serverRules"><a-input v-model:value="form.socks5.server" placeholder="IP address or hostname" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="Port" :name="['socks5', 'port']" :rules="portRules"><a-input-number v-model:value="form.socks5.port" style="width: 100%" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="User name (optional)"><a-input v-model:value="form.socks5.username" autocomplete="off" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="Password (optional)"><a-input-password v-model:value="form.socks5.password" autocomplete="new-password" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="UDP relay"><a-switch v-model:checked="form.socks5.udp" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="TLS to server"><a-switch v-model:checked="form.socks5.tls" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="Skip certificate check"><a-switch v-model:checked="form.socks5.skip_cert_verify" :disabled="!form.socks5.tls" /></a-form-item></a-col>
            </a-row>
          </template>
          <template v-else-if="kind === 'http'">
            <a-row :gutter="16">
              <a-col :span="16"><a-form-item label="HTTP proxy server" :name="['http', 'server']" :rules="serverRules"><a-input v-model:value="form.http.server" placeholder="IP address or hostname" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="Port" :name="['http', 'port']" :rules="portRules"><a-input-number v-model:value="form.http.port" style="width: 100%" /></a-form-item></a-col>
              <a-col :span="24"><a-form-item><a-checkbox v-model:checked="form.http.single">Use this proxy server for all protocols</a-checkbox></a-form-item></a-col>
              <template v-if="!form.http.single">
                <a-col :span="16"><a-form-item label="HTTPS proxy server" :name="['http', 'https_server']" :rules="optionalServerRules"><a-input v-model:value="form.http.https_server" placeholder="Empty: use HTTP proxy" /></a-form-item></a-col>
                <a-col :span="8"><a-form-item label="Port" :name="['http', 'https_port']" :rules="form.http.https_server ? portRules : []"><a-input-number v-model:value="form.http.https_port" style="width: 100%" /></a-form-item></a-col>
                <a-col :span="16"><a-form-item label="FTP proxy server" :name="['http', 'ftp_server']" :rules="optionalServerRules"><a-input v-model:value="form.http.ftp_server" placeholder="Empty: use HTTP proxy" /></a-form-item></a-col>
                <a-col :span="8"><a-form-item label="Port" :name="['http', 'ftp_port']" :rules="form.http.ftp_server ? portRules : []"><a-input-number v-model:value="form.http.ftp_port" style="width: 100%" /></a-form-item></a-col>
              </template>
              <a-col :span="12"><a-form-item label="User name (optional)"><a-input v-model:value="form.http.username" autocomplete="off" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="Password (optional)"><a-input-password v-model:value="form.http.password" autocomplete="new-password" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="TLS to proxy (HTTPS proxy)"><a-switch v-model:checked="form.http.tls" /></a-form-item></a-col>
              <a-col :span="12"><a-form-item label="Skip certificate check"><a-switch v-model:checked="form.http.skip_cert_verify" :disabled="!form.http.tls" /></a-form-item></a-col>
            </a-row>
          </template>
          <template v-else-if="kind === 'hysteria2'">
            <a-form-item label="Paste link (optional)" extra="A hysteria2:// or hy2:// link from the server or the provider fills the fields below">
              <a-row :gutter="8">
                <a-col :span="19"><a-input v-model:value="link" placeholder="hy2://password@host:443/?sni=…#name" autocomplete="off" @press-enter.prevent="applyLink" /></a-col>
                <a-col :span="5"><a-button block :disabled="!link.trim()" @click="applyLink"><template #icon><ImportOutlined /></template>Fill</a-button></a-col>
              </a-row>
            </a-form-item>
            <a-row :gutter="16">
              <a-col :span="16"><a-form-item label="Server" :name="['hysteria2', 'server']" :rules="serverRules"><a-input v-model:value="form.hysteria2.server" placeholder="IP address or hostname" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="Port" :name="['hysteria2', 'port']" :rules="portRules"><a-input-number v-model:value="form.hysteria2.port" style="width: 100%" /></a-form-item></a-col>
              <a-col :span="16">
                <a-form-item label="Port range for hopping (optional)" :name="['hysteria2', 'ports']" :rules="[{ pattern: portsPattern, message: 'Ports and ranges: 443,20000-30000' }]"
                  extra="The client changes the port now and then within the range, past blocks of one port. Overrides the port">
                  <a-input v-model:value="form.hysteria2.ports" placeholder="20000-30000" />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="Hop every, seconds" :name="['hysteria2', 'hop_interval']" :rules="[{ type: 'number', min: 5, max: 3600, message: '5…3600' }]" extra="Empty: 30">
                  <a-input-number v-model:value="form.hysteria2.hop_interval" :disabled="!form.hysteria2.ports.trim()" style="width: 100%" />
                </a-form-item>
              </a-col>
              <a-col :span="24">
                <a-form-item label="Password" :name="['hysteria2', 'password']" :rules="[{ required: true, message: 'Enter password' }]">
                  <a-input-password v-model:value="form.hysteria2.password" autocomplete="new-password" />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="Obfuscation (Salamander)" tooltip="The server must have the same obfuscation and password: it hides that the traffic is QUIC">
                  <a-switch :checked="form.hysteria2.obfs === 'salamander'" @change="(on) => { form.hysteria2.obfs = on ? 'salamander' : '' }" />
                </a-form-item>
              </a-col>
              <a-col :span="16">
                <a-form-item label="Obfuscation password" :name="['hysteria2', 'obfs_password']" :rules="form.hysteria2.obfs ? [{ required: true, message: 'Enter obfuscation password' }] : []">
                  <a-input-password v-model:value="form.hysteria2.obfs_password" :disabled="!form.hysteria2.obfs" autocomplete="new-password" />
                </a-form-item>
              </a-col>
              <a-col :span="16">
                <a-form-item label="Server name, SNI (optional)" :name="['hysteria2', 'sni']" :rules="optionalServerRules" extra="Empty: the server hostname">
                  <a-input v-model:value="form.hysteria2.sni" placeholder="example.com" />
                </a-form-item>
              </a-col>
              <a-col :span="8">
                <a-form-item label="Skip certificate check" tooltip="For a server with a self-signed certificate"><a-switch v-model:checked="form.hysteria2.skip_cert_verify" /></a-form-item>
              </a-col>
              <a-col :span="12">
                <a-form-item label="Upload, Mbit/s (optional)" :name="['hysteria2', 'up']" :rules="speedRules">
                  <a-input-number v-model:value="form.hysteria2.up" style="width: 100%" placeholder="Auto" />
                </a-form-item>
              </a-col>
              <a-col :span="12">
                <a-form-item label="Download, Mbit/s (optional)" :name="['hysteria2', 'down']" :rules="speedRules">
                  <a-input-number v-model:value="form.hysteria2.down" style="width: 100%" placeholder="Auto" />
                </a-form-item>
              </a-col>
              <a-col :span="24">
                <a-alert type="info" show-icon message="Empty speeds: the BBR congestion control finds the speed itself. Given speeds: Hysteria2 sends at them whatever the losses, set them close to the real speed of the link." />
              </a-col>
            </a-row>
          </template>
          <template v-else-if="kind === 'ssh'">
            <a-row :gutter="16">
              <a-col :span="16"><a-form-item label="Server" :name="['ssh', 'server']" :rules="serverRules"><a-input v-model:value="form.ssh.server" placeholder="IP address or hostname" /></a-form-item></a-col>
              <a-col :span="8"><a-form-item label="Port" :name="['ssh', 'port']" :rules="portRules"><a-input-number v-model:value="form.ssh.port" style="width: 100%" /></a-form-item></a-col>
              <a-col :span="12">
                <a-form-item label="User name" :name="['ssh', 'username']" :rules="[{ required: true, pattern: /^\S+$/, message: 'Enter user name' }]">
                  <a-input v-model:value="form.ssh.username" autocomplete="off" placeholder="root" />
                </a-form-item>
              </a-col>
              <a-col :span="12">
                <a-form-item label="Sign in with">
                  <a-radio-group v-model:value="sshAuth">
                    <a-radio value="password">Password</a-radio>
                    <a-radio value="key">Private key</a-radio>
                  </a-radio-group>
                </a-form-item>
              </a-col>
              <a-col :span="24" v-if="sshAuth === 'password'">
                <a-form-item label="Password" :name="['ssh', 'password']" :rules="[{ required: true, message: 'Enter password' }]">
                  <a-input-password v-model:value="form.ssh.password" autocomplete="new-password" />
                </a-form-item>
              </a-col>
              <template v-else>
                <a-col :span="24">
                  <a-form-item label="Private key" :name="['ssh', 'private_key']" :rules="[{ required: true, pattern: /PRIVATE KEY/, message: 'Paste the text of the key: -----BEGIN … PRIVATE KEY-----' }]"
                    extra="The text of the key file (~/.ssh/id_ed25519), not a path. Its public key must be in ~/.ssh/authorized_keys on the server">
                    <a-textarea v-model:value="form.ssh.private_key" :auto-size="{ minRows: 4, maxRows: 10 }" class="mono" spellcheck="false"
                      placeholder="-----BEGIN OPENSSH PRIVATE KEY-----&#10;…&#10;-----END OPENSSH PRIVATE KEY-----" />
                  </a-form-item>
                </a-col>
                <a-col :span="24">
                  <a-form-item label="Key passphrase (optional)" extra="Only for an encrypted key">
                    <a-input-password v-model:value="form.ssh.private_key_passphrase" autocomplete="new-password" />
                  </a-form-item>
                </a-col>
              </template>
              <a-col :span="24">
                <a-form-item label="Server host key (optional)" :name="['ssh', 'host_key']" :rules="[{ validator: checkHostKeys }]"
                  extra="One per line, as ssh-keyscan or /etc/ssh/ssh_host_ed25519_key.pub on the server prints it. Empty: any server key is accepted, so a machine in the middle could pose as the server">
                  <a-textarea v-model:value="form.ssh.host_key" :auto-size="{ minRows: 2, maxRows: 6 }" class="mono" spellcheck="false" placeholder="ssh-ed25519 AAAAC3Nza…" />
                </a-form-item>
              </a-col>
              <a-col :span="24">
                <a-alert type="info" show-icon message="Any server with sshd works as an exit, nothing to install on it. SSH carries TCP only: UDP (QUIC, games, voice) does not go through it." />
              </a-col>
            </a-row>
          </template>
          <template v-else-if="kind === 'openvpn'">
            <a-form-item label="VPN configuration file" :name="['openvpn', 'config']" :rules="[{ required: true, message: 'Upload or paste .ovpn configuration' }]">
              <a-upload :before-upload="readText('openvpn')" :show-upload-list="false" accept=".ovpn,.conf,.txt">
                <a-button size="small" style="margin-bottom: 8px"><template #icon><UploadOutlined /></template>Upload .ovpn file</a-button>
              </a-upload>
              <CodeEditor v-model:value="form.openvpn.config" language="openvpn" :height="280" placeholder="client&#10;dev tun&#10;remote vpn.example.com 1194 udp&#10;…" />
            </a-form-item>
            <a-form-item label="Use DNS servers pushed by VPN" extra="For domains routed to this outbound"><a-switch v-model:checked="form.openvpn.use_dns" /></a-form-item>
            <a-form-item label="Receive routes" extra="Keep a route with the networks pushed by VPN, on while the connection is up"><a-switch v-model:checked="form.openvpn.use_routes" /></a-form-item>
          </template>
          <StaticSites v-else-if="kind === 'static'" ref="sitesRef" :options="form.static" />
          <template v-else>
            <a-form-item :label="`${typeLabels[kind]} configuration`" :name="[kind, 'config']"
              :rules="[{ required: true, message: 'Paste configuration or import it' }, ...(kind === 'wireguard' ? [{ validator: checkPlainWireGuard }] : [])]">
              <a-space style="margin-bottom: 8px" wrap>
                <a-upload :before-upload="readText(kind)" :show-upload-list="false" accept=".conf,.txt">
                  <a-button size="small"><template #icon><UploadOutlined /></template>Upload .conf file</a-button>
                </a-upload>
                <a-upload :before-upload="readCode" :show-upload-list="false" accept="image/*">
                  <a-button size="small"><template #icon><QrcodeOutlined /></template>Scan QR code from image</a-button>
                </a-upload>
                <a-button size="small" @click="importKey"><template #icon><ImportOutlined /></template>Convert vpn:// key</a-button>
              </a-space>
              <CodeEditor v-model:value="form[kind].config" language="amneziawg" :height="300"
                :placeholder="wgPlaceholder" />
            </a-form-item>
            <a-form-item label="Use DNS servers from configuration" extra="For domains routed to this outbound"><a-switch v-model:checked="form[kind].use_dns" /></a-form-item>
            <a-form-item v-if="kind === 'amneziawg'" label="Receive routes" extra="Keep a route with the networks of AllowedIPs, on while the connection is up"><a-switch v-model:checked="form.amneziawg.use_routes" /></a-form-item>
            <a-alert v-else type="info" show-icon message="For your own WireGuard server or a home or office network. It runs inside the router, no extra process. If plain WireGuard does not connect from your network, use an AmneziaWG outbound." />
          </template>
        </a-tab-pane>
        <a-tab-pane v-if="kind === 'openvpn'" key="authentication" force-render>
          <template #tab><IdcardOutlined /> Authentication</template>
          <a-row :gutter="16">
            <a-col :span="12"><a-form-item label="User name (optional)"><a-input v-model:value="form.openvpn.username" autocomplete="off" /></a-form-item></a-col>
            <a-col :span="12"><a-form-item label="User password (optional)"><a-input-password v-model:value="form.openvpn.password" autocomplete="new-password" /></a-form-item></a-col>
            <a-col :span="12">
              <a-form-item label="OTP key (optional)" :name="['openvpn', 'otp_key']" :rules="[{ pattern: /^[A-Za-z2-7 =-]*$/, message: 'Base32 key expected' }]"
                extra="Base32 secret used to answer the challenge (TOTP)">
                <a-input-password v-model:value="form.openvpn.otp_key" autocomplete="off" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="OTP code usage">
                <a-select v-model:value="form.openvpn.otp_mode" :options="otpModes" />
              </a-form-item>
            </a-col>
            <a-col :span="12"><a-form-item label="Private key password (optional)"><a-input-password v-model:value="form.openvpn.key_password" autocomplete="new-password" /></a-form-item></a-col>
          </a-row>
        </a-tab-pane>
        <a-tab-pane v-if="kind !== 'static'" key="dns" force-render>
          <template #tab><GlobalOutlined /> DNS</template>
          <a-alert type="info" show-icon style="margin-bottom: 16px">
            <template #message>
              A domain of a route to this outbound is asked from the servers of this tab<span v-if="configDNS"> and from the DNS servers of the VPN
              (the switch on the {{ typeLabels[kind] }} tab)</span>, so the answer comes from where the traffic leaves.
              Without servers the default ones of Settings are asked. {{ carrierHints[carrierOf(kind, form)] }}
            </template>
          </a-alert>
          <a-form-item label="DNS servers" :name="['dns', 'text']" :rules="[{ validator: checkServers }]" :extra="serversHint">
            <a-textarea v-model:value="form.dns.text" :auto-size="{ minRows: 3, maxRows: 8 }" placeholder="Empty: the default DNS servers" spellcheck="false" />
          </a-form-item>
          <a-form-item label="Send the queries through"
            extra="Another exit is for an outbound that cannot carry DNS. The server address of this outbound itself is never asked through it.">
            <a-select v-model:value="form.dns.exit" :options="exitOptions(targets, outbound ? outbound.id : null)" :disabled="!form.dns.text.trim()" />
          </a-form-item>
        </a-tab-pane>
        <a-tab-pane key="monitoring" force-render>
          <template #tab><HeartOutlined /> Monitoring</template>
          <a-form-item :extra="recoveryHint">
            <a-checkbox v-model:checked="form.recovery.enabled">Restore lost connections</a-checkbox>
          </a-form-item>
          <a-row :gutter="16">
            <a-col :span="12">
              <a-form-item label="Restore after, seconds" :name="['recovery', 'delay']" :rules="range(1, 86400)" extra="Pause before a new series of attempts">
                <a-input-number v-model:value="form.recovery.delay" :disabled="!form.recovery.enabled" style="width: 100%" />
              </a-form-item>
            </a-col>
            <a-col :span="12">
              <a-form-item label="Recovery attempts" :name="['recovery', 'attempts']" :rules="range(0, 1000)" extra="0: unlimited">
                <a-input-number v-model:value="form.recovery.attempts" :disabled="!form.recovery.enabled" style="width: 100%" />
              </a-form-item>
            </a-col>
          </a-row>
          <a-divider v-if="tunnel" style="margin-top: 0" />
          <a-form-item v-if="tunnel" label="Enable monitoring" extra="A failed check is a signal that the connection is lost: reconnection starts without waiting for the tunnel to notice">
            <a-switch v-model:checked="form.monitoring.enabled" />
          </a-form-item>
          <a-alert v-if="tunnel" type="info" show-icon style="margin-bottom: 16px" :message="kind === 'openvpn'
            ? 'Pings the default gateway obtained from the VPN through the tunnel.'
            : 'Opens a TCP connection to the check target through the tunnel.'" />
          <a-row v-if="tunnel" :gutter="16">
            <a-col :span="24" v-if="kind === 'amneziawg'">
              <a-form-item label="Check target (host:port)" :name="['monitoring', 'target']" :rules="[{ pattern: /^[^\s:]+:\d{1,5}$|^\[[0-9a-fA-F:]+\]:\d{1,5}$/, message: 'host:port expected' }]">
                <a-input v-model:value="form.monitoring.target" placeholder="1.1.1.1:443" />
              </a-form-item>
            </a-col>
            <a-col :span="12"><a-form-item label="Check every, seconds" :name="['monitoring', 'interval']" :rules="range(5, 3600)"><a-input-number v-model:value="form.monitoring.interval" style="width: 100%" /></a-form-item></a-col>
            <a-col :span="12"><a-form-item label="Wait for response, seconds" :name="['monitoring', 'timeout']" :rules="range(1, 60)"><a-input-number v-model:value="form.monitoring.timeout" style="width: 100%" /></a-form-item></a-col>
            <a-col :span="12"><a-form-item label="If check fails, repeat it, times" :name="['monitoring', 'retries']" :rules="range(1, 20)"><a-input-number v-model:value="form.monitoring.retries" style="width: 100%" /></a-form-item></a-col>
          </a-row>
        </a-tab-pane>
      </a-tabs>
    </a-form>
  </a-modal>
</template>

<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { message, Modal } from 'ant-design-vue'
import { ControlOutlined, GlobalOutlined, HeartOutlined, IdcardOutlined, ImportOutlined, ProfileOutlined, QrcodeOutlined, UploadOutlined } from '@ant-design/icons-vue'
import { api, id } from '../api'
import { typeLabels } from '../format'
import { idFrom, parseHysteria2, portsPattern } from '../hysteria2'
import { hostKeyProblem } from '../ssh'
import { amneziaKeys } from '../wireguard'
import { carrierHints, carrierOf, checkServers, exitOptions, serversHint, splitServers } from '../dns'
import CodeEditor from '../components/CodeEditor.vue'
import StaticSites from '../components/StaticSites.vue'

const props = defineProps({
  open: Boolean,
  outbound: { type: Object, default: null },
  kind: { type: String, default: 'host' }
})
const emit = defineEmits(['update:open', 'saved'])

const shortLabels = { host: 'HOST', socks5: 'SOCKS5', http: 'HTTP', hysteria2: 'Hysteria2', ssh: 'SSH', openvpn: 'OpenVPN', wireguard: 'WireGuard', amneziawg: 'AmneziaWG', static: 'Static' }
const idPattern = /^$|^[A-Za-z0-9]([A-Za-z0-9 _.-]{0,46}[A-Za-z0-9_.-])?$/
const ipPattern = /^$|^(\d{1,3}\.){3}\d{1,3}$|^[0-9a-fA-F:]+$/
const hostPattern = /^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$|^[0-9a-fA-F:]+$/
const serverRules = [{ required: true, pattern: hostPattern, message: 'Enter IP address or hostname' }]
const optionalServerRules = [{ pattern: new RegExp(`^$|${hostPattern.source}`), message: 'Enter IP address or hostname' }]
const portRules = [{ required: true, type: 'number', min: 1, max: 65535, message: '1…65535' }]
const otpModes = [
  { value: 'challenge', label: 'Answer the CHALLENGE prompt' },
  { value: 'append', label: 'Append code to the password' }
]
const speedRules = [{ type: 'number', min: 0, max: 100000, message: '0…100000' }]
const range = (min, max) => [{ required: true, type: 'number', min, max, message: `${min}…${max}` }]

const formRef = ref()
const sitesRef = ref()
const tab = ref('general')
const busy = ref(false)
const interfaces = ref([])
const targets = ref([])
const form = reactive({})
const link = ref('')
const sshAuth = ref('password')

const tunnel = computed(() => props.kind === 'openvpn' || props.kind === 'amneziawg')
const configDNS = computed(() => tunnel.value || props.kind === 'wireguard')
const wgPlaceholder = computed(() => ['[Interface]', 'PrivateKey = …', 'Address = 10.8.1.2/32', ...(props.kind === 'amneziawg' ? ['Jc = 4', '…'] : []),
  '[Peer]', 'PublicKey = …', 'Endpoint = host:port', 'AllowedIPs = 0.0.0.0/0'].join('\n'))
const authFields = ['username', 'password', 'otp_key', 'otp_mode', 'key_password']
const verboseHint = computed(() => tunnel.value ? 'Detailed debug log: Proximity messages, traced connections and maximum verbosity of the tunnel' : 'Detailed debug log: Proximity messages and traced connections')
const autostartHint = 'Off: after the router starts the outbound stays stopped until Start. An outbound that was stopped or failed is not started again.'
const attemptsHint = computed(() => tunnel.value
  ? 'When all attempts in a row fail, the tunnel is restored as set on the Monitoring tab; without recovery it fails and stays down until Start or Restart'
  : 'When all attempts in a row fail, the outbound is marked failed and is checked again as set on the Monitoring tab')
const recoveryHint = computed(() => tunnel.value
  ? 'When all connection attempts fail, the tunnel waits and starts a new series of attempts. Errors that need your action (wrong credentials, rejected certificate, bad configuration) are not retried. Off: the tunnel fails and stays down until Start or Restart'
  : 'A failed outbound is checked again after the pause and returns to good by itself. Off: it stays failed until Restart')
const title = computed(() => props.outbound ? `Edit ${shortLabels[props.kind]} outbound '${props.outbound.id}'` : `Add ${shortLabels[props.kind]} outbound`)
const interfaceOptions = computed(() => interfaces.value.map((item) => ({
  value: item.name,
  label: `${item.name} (${item.state}${item.addresses.length ? `, ${item.addresses.join(', ')}` : ''})`
})))

function defaults(kind) {
  return {
    id: '', type: kind, enabled: true, autostart: true, attempts: 3, reconnect_timeout: 10, statistics: true, verbose: false,
    host: { mode: 'default', interface: undefined, gateway: '' },
    socks5: { server: '', port: 1080, username: '', password: '', tls: false, skip_cert_verify: false, udp: true },
    hysteria2: { server: '', port: 443, ports: '', hop_interval: null, password: '', obfs: '', obfs_password: '', sni: '', skip_cert_verify: false, up: null, down: null },
    ssh: { server: '', port: 22, username: '', password: '', private_key: '', private_key_passphrase: '', host_key: '' },
    http: { server: '', port: 3128, single: true, https_server: '', https_port: 3128, ftp_server: '', ftp_port: 3128, username: '', password: '', tls: false, skip_cert_verify: false },
    openvpn: { config: '', username: '', password: '', otp_key: '', otp_mode: 'challenge', key_password: '', use_dns: true, use_routes: false },
    wireguard: { config: '', use_dns: true },
    amneziawg: { config: '', use_dns: true, use_routes: false },
    static: { sites: [] },
    monitoring: { enabled: true, interval: 30, timeout: 5, retries: 3, target: '1.1.1.1:443' },
    recovery: { enabled: true, delay: 60, attempts: 0 },
    dns: { servers: [], exit: '' }
  }
}

watch(() => props.open, async (opened) => {
  if (!opened) return
  tab.value = 'general'
  link.value = ''
  const initial = defaults(props.kind)
  const source = props.outbound ? JSON.parse(JSON.stringify(props.outbound)) : {}
  for (const key of Object.keys(initial)) {
    const value = source[key]
    form[key] = value && typeof value === 'object' ? { ...initial[key], ...value } : value !== undefined ? value : initial[key]
  }
  form.dns = { text: (form.dns.servers || []).join('\n'), exit: form.dns.exit || '' }
  sshAuth.value = form.ssh.private_key ? 'key' : 'password'
  try {
    targets.value = await api.get('/api/targets', true)
  } catch (error) {
    targets.value = []
  }
  if (props.kind === 'host') {
    try {
      interfaces.value = await api.get('/api/interfaces', true)
    } catch (error) {
      interfaces.value = []
    }
  }
})

function readText(target) {
  return (file) => {
    const reader = new FileReader()
    reader.onload = () => { form[target].config = String(reader.result) }
    reader.readAsText(file)
    return false
  }
}

async function convert(text) {
  try {
    form[props.kind].config = (await api.post('/api/import/amneziawg', { text })).config
    message.success('Configuration imported')
  } catch (error) {
    message.error(error.message)
  }
}

function readCode(file) {
  const reader = new FileReader()
  reader.onload = () => {
    const image = new Image()
    image.onload = async () => {
      // NOTE: The QR decoder is a quarter of the bundle and is needed only here, so it is loaded on
      // the first use.
      const { default: jsQR } = await import('jsqr')
      const canvas = document.createElement('canvas')
      canvas.width = image.naturalWidth
      canvas.height = image.naturalHeight
      const context = canvas.getContext('2d')
      context.drawImage(image, 0, 0)
      const pixels = context.getImageData(0, 0, canvas.width, canvas.height)
      const code = jsQR(pixels.data, pixels.width, pixels.height)
      if (code && code.data) {
        convert(code.data)
      } else {
        message.error('QR code is not found in the image')
      }
    }
    image.onerror = () => message.error('Cannot read the image')
    image.src = String(reader.result)
  }
  reader.readAsDataURL(file)
  return false
}

async function checkHostKeys(_, text) {
  const problem = hostKeyProblem(text)
  if (problem) throw new Error(problem)
}

function applyLink() {
  try {
    const { name, options } = parseHysteria2(link.value)
    Object.assign(form.hysteria2, options, { hop_interval: null, up: options.up || null, down: options.down || null })
    if (!form.id && idFrom(name) && idPattern.test(idFrom(name))) form.id = idFrom(name)
    link.value = ''
    message.success(options.password ? 'Link applied' : 'Link applied; it has no password, enter it')
  } catch (error) {
    message.error(error.message)
  }
}

async function checkPlainWireGuard(_, text) {
  const keys = amneziaKeys(text)
  if (keys.length) throw new Error(`AmneziaWG keys (${keys.join(', ')}): use an AmneziaWG outbound for this configuration`)
}

function importKey() {
  const text = form[props.kind].config.trim()
  if (!text.startsWith('vpn://')) {
    Modal.info({ title: 'Convert vpn:// key', content: 'Paste the Amnezia key (vpn://…) into the configuration field and press this button again.' })
    return
  }
  convert(text)
}

async function save() {
  try {
    await formRef.value.validate()
  } catch (failure) {
    const first = failure.errorFields && failure.errorFields[0]
    if (first) {
      const group = String(first.name[0])
      tab.value = group === 'dns' ? 'dns' : group === 'monitoring' || group === 'recovery' ? 'monitoring' : ['id', 'attempts', 'reconnect_timeout'].includes(group) ? 'general'
        : group === 'openvpn' && authFields.includes(String(first.name[1])) ? 'authentication' : 'type'
    }
    return
  }
  const problem = props.kind === 'static' && sitesRef.value ? sitesRef.value.problem() : ''
  if (problem) {
    tab.value = 'type'
    message.error(problem)
    return
  }
  const body = {
    id: form.id, type: props.kind, enabled: form.enabled, autostart: form.autostart, attempts: form.attempts,
    reconnect_timeout: form.reconnect_timeout, statistics: form.statistics, verbose: form.verbose,
    recovery: { ...form.recovery }, dns: { servers: splitServers(form.dns.text), exit: form.dns.text.trim() ? form.dns.exit : '' }
  }
  body[props.kind] = { ...form[props.kind] }
  if (props.kind === 'static') {
    body.static = {
      sites: form.static.sites.map((site) => ({
        hosts: site.hosts,
        files: site.files.map(({ path, type, status, hash, size }) => ({ path, type, status, hash, size }))
      }))
    }
  }
  if (props.kind === 'hysteria2') {
    const options = body.hysteria2
    body.hysteria2 = { ...options, ports: options.ports.replace(/\s/g, ''), hop_interval: options.hop_interval || 0, up: options.up || 0, down: options.down || 0 }
  }
  if (props.kind === 'ssh') {
    body.ssh = sshAuth.value === 'key' ? { ...body.ssh, password: '' } : { ...body.ssh, private_key: '', private_key_passphrase: '' }
  }
  if (props.kind === 'host' && body.host.mode !== 'interface') {
    body.host = { ...body.host, mode: 'default', interface: '', gateway: '' }
  }
  if (tunnel.value) {
    body.monitoring = { ...form.monitoring }
  }
  busy.value = true
  try {
    if (props.outbound) {
      await api.put(`/api/outbounds/${id(props.outbound.id)}`, body)
    } else {
      await api.post('/api/outbounds', body)
    }
    message.success('Outbound saved')
    emit('update:open', false)
    emit('saved')
  } catch (error) {
    message.error(error.message)
  } finally {
    busy.value = false
  }
}
</script>
