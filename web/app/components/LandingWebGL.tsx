"use client";

import { useEffect, useRef } from "react";

export default function LandingWebGL() {
  const canvasRef = useRef<HTMLCanvasElement | null>(null);

  useEffect(() => {
    const canvas = canvasRef.current;
    if (!canvas) return;
    const gl = canvas.getContext("webgl", { antialias: true });
    if (!gl) return;

    const vertexSource = `
      attribute vec2 position;
      void main() {
        gl_Position = vec4(position, 0.0, 1.0);
      }
    `;

    const fragmentSource = `
      precision highp float;
      uniform vec2 u_resolution;
      uniform float u_time;
      uniform sampler2D u_moon;

      mat2 rot(float a) {
        float c = cos(a);
        float s = sin(a);
        return mat2(c, -s, s, c);
      }

      vec3 rotY(vec3 p, float a) {
        float c = cos(a);
        float s = sin(a);
        return vec3(c * p.x + s * p.z, p.y, -s * p.x + c * p.z);
      }

      void main() {
        vec2 uv = gl_FragCoord.xy / u_resolution;
        vec2 p = uv * 2.0 - 1.0;
        p.x *= u_resolution.x / u_resolution.y;

        float t = u_time * 0.35;
        vec3 ro = vec3(0.0, 0.0, 2.2);
        vec3 rd = normalize(vec3(p, -1.8));

        vec3 center = vec3(0.72, 0.05, 0.0);
        float radius = 0.74;
        vec3 oc = ro - center;
        float b = dot(oc, rd);
        float c = dot(oc, oc) - radius * radius;
        float h = b * b - c;

        vec2 gv = uv - vec2(0.55, 0.52);
        gv.x *= u_resolution.x / u_resolution.y;
        float vignette = smoothstep(0.95, 0.2, length(gv));
        float bg = mix(0.99, 0.92, vignette);
        float sweep = sin((uv.x + uv.y + t * 0.08) * 50.0) * 0.003;
        vec3 color = vec3(bg + sweep);

        if (h > 0.0) {
          float tHit = -b - sqrt(h);
          if (tHit > 0.0) {
            vec3 pos = ro + rd * tHit;
            vec3 normal = normalize(pos - center);
            vec3 spinNormal = rotY(normal, t * 0.55);

            vec3 light = normalize(vec3(-0.75, 0.2, 0.6));
            vec3 viewDir = normalize(-rd);
            float spec = pow(max(dot(reflect(-light, spinNormal), viewDir), 0.0), 22.0);
            float rim = pow(1.0 - max(dot(spinNormal, viewDir), 0.0), 2.6);

            vec2 tex = vec2(atan(spinNormal.z, spinNormal.x) / 6.28318 + 0.5,
                            asin(spinNormal.y) / 3.14159 + 0.5);
            vec3 texColor = texture2D(u_moon, vec2(fract(tex.x), tex.y)).rgb;
            float albedo = dot(texColor, vec3(0.3333));
            albedo = mix(0.18, 1.0, albedo);

            float diffuse = clamp(dot(spinNormal, light), 0.0, 1.0);
            float lightTerm = 0.08 + diffuse * 0.95 + spec * 0.35 + rim * 0.25;
            color = vec3(albedo * lightTerm);
          }
        }

        gl_FragColor = vec4(color, 1.0);
      }
    `;

    const compile = (type: number, source: string) => {
      const shader = gl.createShader(type);
      if (!shader) return null;
      gl.shaderSource(shader, source);
      gl.compileShader(shader);
      if (!gl.getShaderParameter(shader, gl.COMPILE_STATUS)) {
        gl.deleteShader(shader);
        return null;
      }
      return shader;
    };

    const vs = compile(gl.VERTEX_SHADER, vertexSource);
    const fs = compile(gl.FRAGMENT_SHADER, fragmentSource);
    if (!vs || !fs) return;

    const program = gl.createProgram();
    if (!program) return;
    gl.attachShader(program, vs);
    gl.attachShader(program, fs);
    gl.linkProgram(program);
    if (!gl.getProgramParameter(program, gl.LINK_STATUS)) return;

    const buffer = gl.createBuffer();
    if (!buffer) return;
    gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
    gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-1, -1, 3, -1, -1, 3]), gl.STATIC_DRAW);

    const positionLocation = gl.getAttribLocation(program, "position");
    const resolutionLocation = gl.getUniformLocation(program, "u_resolution");
    const timeLocation = gl.getUniformLocation(program, "u_time");
    const moonLocation = gl.getUniformLocation(program, "u_moon");
    const texture = gl.createTexture();
    if (!texture) return;
    gl.bindTexture(gl.TEXTURE_2D, texture);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_S, gl.REPEAT);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR);
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MAG_FILTER, gl.LINEAR);
    gl.texImage2D(
      gl.TEXTURE_2D,
      0,
      gl.RGB,
      1,
      1,
      0,
      gl.RGB,
      gl.UNSIGNED_BYTE,
      new Uint8Array([200, 200, 200]),
    );
    let start = performance.now();
    let frame = 0;

    const resize = () => {
      const { innerWidth, innerHeight, devicePixelRatio } = window;
      canvas.width = Math.floor(innerWidth * devicePixelRatio);
      canvas.height = Math.floor(innerHeight * devicePixelRatio);
      canvas.style.width = `${innerWidth}px`;
      canvas.style.height = `${innerHeight}px`;
      gl.viewport(0, 0, canvas.width, canvas.height);
    };

    const render = () => {
      frame = requestAnimationFrame(render);
      gl.useProgram(program);
      gl.bindBuffer(gl.ARRAY_BUFFER, buffer);
      gl.enableVertexAttribArray(positionLocation);
      gl.vertexAttribPointer(positionLocation, 2, gl.FLOAT, false, 0, 0);
      gl.uniform2f(resolutionLocation, canvas.width, canvas.height);
      gl.uniform1f(timeLocation, (performance.now() - start) / 1000);
      gl.activeTexture(gl.TEXTURE0);
      gl.bindTexture(gl.TEXTURE_2D, texture);
      if (moonLocation) {
        gl.uniform1i(moonLocation, 0);
      }
      gl.drawArrays(gl.TRIANGLES, 0, 3);
    };

    resize();
    const image = new Image();
    image.src = "/assets/moon_1024.jpg";
    image.onload = () => {
      gl.bindTexture(gl.TEXTURE_2D, texture);
      gl.pixelStorei(gl.UNPACK_FLIP_Y_WEBGL, 1);
      gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGB, gl.RGB, gl.UNSIGNED_BYTE, image);
      gl.generateMipmap(gl.TEXTURE_2D);
    };
    render();
    window.addEventListener("resize", resize);
    return () => {
      window.removeEventListener("resize", resize);
      cancelAnimationFrame(frame);
      gl.deleteBuffer(buffer);
      gl.deleteProgram(program);
      gl.deleteShader(vs);
      gl.deleteShader(fs);
    };
  }, []);

  return <canvas ref={canvasRef} className="absolute inset-0 z-0 h-full w-full" aria-hidden="true" />;
}
