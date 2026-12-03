#!/bin/sh
# Run sd-server on the VM and forward it to http://127.0.0.1:1234 on this Mac.
# The server only listens on the VM's loopback. Ctrl-C stops both.
exec ssh -t -o ExitOnForwardFailure=yes -L 127.0.0.1:1234:127.0.0.1:1234 llm '
cd ~/sdcpp && exec ./src/build/bin/sd-server \
  --listen-ip 127.0.0.1 --listen-port 1234 \
  --diffusion-model models/qwen_image_2.1_turbo_int8_convrot.safetensors \
  --vae models/qwen_image_2.1_vae_bf16.safetensors \
  --llm models/Qwen3VL-8B-Instruct-Q4_K_M.gguf \
  --llm_vision models/mmproj-Qwen3VL-8B-Instruct-F16.gguf \
  --offload-to-cpu -v'
