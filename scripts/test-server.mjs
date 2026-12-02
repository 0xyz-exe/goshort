import { spawn } from 'node:child_process';
import process from 'node:process';

const isWindows = process.platform === 'win32';
const args = ['compose', 'up', '--build'];
const child = spawn(isWindows ? 'docker.exe' : 'docker', args, {
  stdio: 'inherit',
  shell: isWindows,
  env: process.env,
});
child.on('error', (error) => { console.error('Could not start Docker Compose:', error.message); process.exitCode = 1; });
child.on('exit', (code, signal) => { process.exitCode = code ?? (signal ? 1 : 0); });
for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => child.kill(signal));
