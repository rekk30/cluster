# macbook16 host files (manual)

Hand-applied host tweaks for `macbook16` (MacBookPro16,1, `100.96.114.116`). No playbook, job or script delivers these; each host directory is a recovery copy, not a delivery source.

| File | Installed to |
| --- | --- |
| `30-amdgpu-pm.rules` | `/etc/udev/rules.d/` — AMD dGPU forced to `power_dpm_force_performance_level=high` |
| `grub-ui.cfg` | `/etc/default/grub.d/10-ui.cfg` — visible 10 s menu, `gfxmode=1280x800`, `DejaVuSansMono24.pf2` |
| `mbp16-performance` + `.service` | `/usr/local/sbin/` + `/etc/systemd/system/` — CPU governor `performance`, AMD GPU profile |
| `mbp16-fan-control` + `.service` | same — temperature-driven fan curve; uses `applesmc` on current T2 kernel, falls back to `macsmc_hwmon`; conflicts with `t2fanrd` |
| `90-lid.conf` | `/etc/systemd/logind.conf.d/` — lid close powers off on battery, stays online on AC |

```sh
cd config/hosts/macbook16

sudo install -m 0644 30-amdgpu-pm.rules /etc/udev/rules.d/
sudo udevadm control --reload-rules && sudo udevadm trigger

sudo install -m 0644 grub-ui.cfg /etc/default/grub.d/10-ui.cfg
sudo update-grub   # menu visible after reboot

sudo install -m 0755 mbp16-performance mbp16-fan-control /usr/local/sbin/
sudo install -m 0644 mbp16-performance.service mbp16-fan-control.service /etc/systemd/system/
sudo systemctl enable --now mbp16-performance.service mbp16-fan-control.service

sudo install -d -m 0755 /etc/systemd/logind.conf.d
sudo install -m 0644 90-lid.conf /etc/systemd/logind.conf.d/
sudo systemctl reload systemd-logind
```

Verified 2026-11-14: fan control and logind lid policy match live macbook16; host files otherwise last verified 2026-11-06. Nothing checks for drift — compare `sha256sum` before trusting a copy.
