FROM nvidia/cuda:12.6.0-base-ubuntu24.04
COPY runtime/ /opt/llama/
ENV LD_LIBRARY_PATH=/opt/llama:/usr/local/nvidia/lib:/usr/local/nvidia/lib64
USER 1000:1000
ENTRYPOINT ["/opt/llama/llama-server"]
